package metric

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var _ Kafka = (*kafkaMetrics)(nil)

type kafkaMetrics struct {
	messagesProcessed  *prometheus.CounterVec
	messagesFailed     *prometheus.CounterVec
	consumerGroupLag   *prometheus.GaugeVec
	processingDuration *prometheus.HistogramVec
}

func newKafkaMetrics(registry *promRegistry) *kafkaMetrics {
	processed := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kafka_messages_processed_total",
			Help: "Total number of processed Kafka messages",
		},
		[]string{labelTopic, labelPartition},
	)

	failed := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kafka_messages_failed_total",
			Help: "Total number of failed Kafka messages",
		},
		[]string{labelTopic, labelPartition, labelReason},
	)

	lag := prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "kafka_consumer_group_lag",
			Help: "Consumer group lag for Kafka partitions",
		},
		[]string{labelTopic, labelPartition},
	)

	processingDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "kafka_message_processing_duration_seconds",
			Help:    "Duration of Kafka message processing (from fetch to commit or DLQ)",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
		},
		[]string{"topic", "partition", "result"},
	)

	registry.registry.MustRegister(processed, failed, lag, processingDuration)

	return &kafkaMetrics{
		messagesProcessed:  processed,
		messagesFailed:     failed,
		consumerGroupLag:   lag,
		processingDuration: processingDuration,
	}
}

func (m *kafkaMetrics) MessageProcessed(topic string, partition int) {
	m.messagesProcessed.WithLabelValues(topic, partitionString(partition)).Add(1)
}

func (m *kafkaMetrics) MessageFailed(topic string, partition int, reason string) {
	m.messagesFailed.WithLabelValues(topic, partitionString(partition), reason).Add(1)
}

func (m *kafkaMetrics) ConsumerGroupLag(topic string, partition int, lag int64) {
	m.consumerGroupLag.WithLabelValues(topic, partitionString(partition)).Set(float64(lag))
}

func (m *kafkaMetrics) ObserveProcessing(topic string, partition int, result string, d time.Duration) {
	m.processingDuration.WithLabelValues(topic, partitionString(partition), result).Observe(d.Seconds())
}

func partitionString(partition int) string {
	if partition == -1 {
		return "all"
	}
	return strconv.Itoa(partition)
}
