//nolint:mnd
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"wbtest/internal/entity"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"golang.org/x/time/rate"
)

type config struct {
	brokers    string
	topic      string
	ratePerSec int
	workers    int
	total      int
	duration   time.Duration
	logEvery   time.Duration
	itemsCount int
}

func main() {
	cfg := config{}
	flag.StringVar(&cfg.brokers, "brokers", "kafka:29092", "Kafka bootstrap brokers, comma separated")
	flag.StringVar(&cfg.topic, "topic", "orders-dev", "Kafka topic")
	flag.IntVar(&cfg.ratePerSec, "rate", 300, "Target messages per second")
	flag.IntVar(&cfg.workers, "workers", 4, "Number of producer workers")
	flag.IntVar(&cfg.total, "count", 0, "Total messages to send (0 = unlimited, use -duration)")
	flag.DurationVar(&cfg.duration, "duration", 0, "Test duration (0 = unlimited, use -count)")
	flag.DurationVar(&cfg.logEvery, "log-every", 5*time.Second, "Progress log interval")
	flag.IntVar(&cfg.itemsCount, "items", 3, "Fixed number of items per order")
	flag.Parse()

	if cfg.ratePerSec <= 0 {
		log.Fatalf("rate must be > 0, got %d", cfg.ratePerSec)
	}
	if cfg.workers <= 0 {
		log.Fatalf("workers must be > 0, got %d", cfg.workers)
	}
	if cfg.total <= 0 && cfg.duration <= 0 {
		log.Fatalf("either -count > 0 or -duration > 0 must be set")
	}
	if cfg.itemsCount <= 0 {
		log.Fatalf("items must be > 0, got %d", cfg.itemsCount)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if cfg.duration > 0 {
		var dctx context.Context
		dctx, cancel = context.WithTimeout(ctx, cfg.duration)
		ctx = dctx
		defer cancel()
	}

	writer := &kafka.Writer{
		Addr:         kafka.TCP(cfg.brokers),
		Topic:        cfg.topic,
		Balancer:     &kafka.LeastBytes{},
		RequiredAcks: kafka.RequireAll,
		Async:        false,
		BatchSize:    1,
		MaxAttempts:  10,
	}
	defer writer.Close()

	limiter := rate.NewLimiter(rate.Limit(cfg.ratePerSec), cfg.ratePerSec)

	var sentOK, sentErr atomic.Int64
	var remaining atomic.Int64
	remaining.Store(int64(cfg.total))

	start := time.Now()
	log.Printf("start: topic=%s brokers=%s rate=%d/s workers=%d count=%d duration=%v items=%d",
		cfg.topic, cfg.brokers, cfg.ratePerSec, cfg.workers, cfg.total, cfg.duration, cfg.itemsCount)

	var wg sync.WaitGroup
	for i := range cfg.workers {
		wg.Add(1)
		go func(_ int) {
			defer wg.Done()
			produceLoop(ctx, writer, limiter, &sentOK, &sentErr, &remaining, cfg)
		}(i)
	}

	progressCtx, progressCancel := context.WithCancel(ctx)
	defer progressCancel()
	go progressLoop(progressCtx, &sentOK, &sentErr, cfg.logEvery)

	wg.Wait()
	elapsed := time.Since(start)
	log.Printf("done: ok=%d err=%d elapsed=%s rate=%.1f msg/s",
		sentOK.Load(), sentErr.Load(), elapsed.Round(time.Millisecond),
		float64(sentOK.Load())/elapsed.Seconds(),
	)
}

func produceLoop(
	ctx context.Context,
	writer *kafka.Writer,
	limiter *rate.Limiter,
	sentOK, sentErr, remaining *atomic.Int64,
	cfg config,
) {
	for {
		if ctx.Err() != nil {
			return
		}
		if cfg.total > 0 {
			if remaining.Add(-1) < 0 {
				return
			}
		}
		if err := limiter.Wait(ctx); err != nil {
			return
		}
		msg, err := buildMessage(cfg.itemsCount)
		if err != nil {
			sentErr.Add(1)
			continue
		}
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = writer.WriteMessages(writeCtx, msg)
		cancel()
		if err != nil {
			sentErr.Add(1)
			continue
		}
		sentOK.Add(1)
	}
}

func progressLoop(ctx context.Context, sentOK, sentErr *atomic.Int64, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	var lastOK, lastErr int64
	lastAt := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			ok := sentOK.Load()
			err := sentErr.Load()
			dt := now.Sub(lastAt).Seconds()
			log.Printf("progress: ok=%d err=%d (+%d/+%d in %.1fs, %.1f msg/s)",
				ok, err, ok-lastOK, err-lastErr, dt, float64(ok-lastOK)/dt)
			lastOK, lastErr, lastAt = ok, err, now
		}
	}
}

func buildMessage(itemsCount int) (kafka.Message, error) {
	order := generateFakeOrder(itemsCount)
	value, err := json.Marshal(order)
	if err != nil {
		return kafka.Message{}, fmt.Errorf("marshal order: %w", err)
	}
	return kafka.Message{
		Key:   []byte(order.OrderUID.String()),
		Value: value,
		Headers: []kafka.Header{{
			Key:   "produced_at",
			Value: []byte(strconv.FormatInt(time.Now().UnixMilli(), 10)),
		}},
	}, nil
}

func generateFakeOrder(itemsCount int) *entity.Order {
	items := make([]*entity.Item, 0, itemsCount)
	for range itemsCount {
		items = append(items, generateFakeItem())
	}
	return &entity.Order{
		OrderUID:          uuid.New(),
		TrackNumber:       gofakeit.UUID(),
		Entry:             "entry",
		Delivery:          generateFakeDelivery(),
		Payment:           generateFakePayment(),
		Items:             items,
		Locale:            "en",
		InternalSignature: gofakeit.UUID(),
		CustomerID:        gofakeit.Username(),
		DeliveryService:   "dpd",
		Shardkey:          "1",
		SmID:              gofakeit.Number(1, 10),
		DateCreated:       time.Now(),
		OofShard:          "1",
	}
}

func generateFakeDelivery() *entity.Delivery {
	return &entity.Delivery{
		Name:    gofakeit.Name(),
		Phone:   gofakeit.Phone(),
		Zip:     gofakeit.Zip(),
		City:    gofakeit.City(),
		Address: gofakeit.Address().Address,
		Region:  gofakeit.State(),
		Email:   gofakeit.Email(),
	}
}

func generateFakePayment() *entity.Payment {
	return &entity.Payment{
		Transaction:  uuid.New(),
		RequestID:    uuid.New(),
		Currency:     "USD",
		Provider:     "card",
		Amount:       uint64(gofakeit.UintRange(1000, 10000)),
		PaymentDt:    time.Now().Unix(),
		Bank:         gofakeit.BS(),
		DeliveryCost: uint64(gofakeit.UintRange(100, 500)),
		GoodsTotal:   uint64(gofakeit.UintRange(500, 9000)),
		CustomFee:    uint64(gofakeit.UintRange(0, 100)),
	}
}

func generateFakeItem() *entity.Item {
	return &entity.Item{
		ChrtID:      uint64(gofakeit.UintRange(10000, 99999)),
		TrackNumber: gofakeit.UUID(),
		Price:       uint64(gofakeit.UintRange(100, 1000)),
		Rid:         uuid.New(),
		Name:        gofakeit.ProductName(),
		Sale:        gofakeit.Number(0, 50),
		Size:        "M",
		TotalPrice:  uint64(gofakeit.UintRange(50, 950)),
		NMID:        uint64(gofakeit.UintRange(1000000, 9999999)),
		Brand:       gofakeit.Company(),
		Status:      gofakeit.Number(1, 5),
	}
}
