// nolint: gocognit, nestif, maintidx
package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"wbtest/internal/entity"
	mock_repository "wbtest/internal/repository/mock"
	"wbtest/internal/service"
	mock_cache "wbtest/pkg/cache/mock"
	mock_logger "wbtest/pkg/logger/mock"
	"wbtest/pkg/storage/postgres"
	mock_transaction "wbtest/pkg/storage/postgres/transaction/mock"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
)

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
		Currency:     gofakeit.CurrencyShort(),
		Provider:     gofakeit.Word(),
		Amount:       uint64(gofakeit.UintRange(1000, 10000)),
		PaymentDt:    gofakeit.DateRange(time.Now().AddDate(-1, 0, 0), time.Now()).Unix(),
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
		Size:        gofakeit.Word(),
		TotalPrice:  uint64(gofakeit.UintRange(50, 950)),
		NMID:        uint64(gofakeit.UintRange(1000000, 9999999)),
		Brand:       gofakeit.Company(),
		Status:      gofakeit.Number(1, 5),
	}
}

func generateFakeOrder() *entity.Order {
	orderUID := uuid.New()
	itemsCount := gofakeit.Number(1, 5)
	items := make([]*entity.Item, 0, itemsCount)

	for range itemsCount {
		items = append(items, generateFakeItem())
	}

	return &entity.Order{
		OrderUID:          orderUID,
		TrackNumber:       gofakeit.UUID(),
		Entry:             gofakeit.LetterN(10),
		Delivery:          generateFakeDelivery(),
		Payment:           generateFakePayment(),
		Items:             items,
		Locale:            gofakeit.LetterN(2),
		InternalSignature: gofakeit.UUID(),
		CustomerID:        gofakeit.Username(),
		DeliveryService:   gofakeit.Word(),
		Shardkey:          gofakeit.Word(),
		SmID:              gofakeit.Number(1, 10),
		DateCreated:       gofakeit.Date(),
		OofShard:          gofakeit.LetterN(1),
	}
}

type createOrderTestInput struct {
	order *entity.Order
}

type createOrderTestExpected struct {
	order *entity.Order
	err   error
}

func TestOrderService_CreateOrder(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	testCases := []struct {
		desc  string
		setup func() *entity.Order
		mocks func(
			orderRepo *mock_repository.MockOrderRepository,
			deliveryRepo *mock_repository.MockDeliveryRepository,
			paymentRepo *mock_repository.MockPaymentRepository,
			itemRepo *mock_repository.MockItemRepository,
			txManager *mock_transaction.MockManager,
			logger *mock_logger.MockLogger,
			cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
			order *entity.Order,
		)
		input    createOrderTestInput
		expected createOrderTestExpected
	}{
		{
			desc:  "Success",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				paymentRepo *mock_repository.MockPaymentRepository,
				itemRepo *mock_repository.MockItemRepository,
				txManager *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				txManager.EXPECT().ExecuteInTransaction(
					ctx, "CreateOrder", gomock.Any(),
				).DoAndReturn(func(
					_ context.Context,
					_ string,
					txFunc func(postgres.QueryExecuter) error,
				) error {
					return txFunc(nil)
				}).Times(1)

				orderRepo.EXPECT().Create(ctx, nil, gomock.Eq(order)).
					Return(order, nil).Times(1)

				deliveryRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Delivery)).
					Return(order.Delivery, nil).Times(1)

				paymentRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Payment)).
					Return(order.Payment, nil).Times(1)

				itemRepo.EXPECT().Create(
					ctx, nil, gomock.Eq(order.OrderUID), gomock.Eq(order.Items),
				).Return(nil).Times(1)

				cache.EXPECT().Put(order.OrderUID, gomock.Eq(order), gomock.Any()).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order created successfully", gomock.Any()).
					Times(1)
			},
			input: createOrderTestInput{
				order: nil,
			},
			expected: createOrderTestExpected{
				order: nil,
				err:   nil,
			},
		},
		{
			desc:  "DuplicateOrder",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				_ *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(order, nil).Times(1)
			},
			input: createOrderTestInput{order: nil},
			expected: createOrderTestExpected{
				order: nil,
				err:   nil,
			},
		},
		{
			desc: "InvalidOrder_MissingDelivery",
			setup: func() *entity.Order {
				order := generateFakeOrder()
				order.Delivery = nil
				return order
			},
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				_ *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order validation failed", gomock.Any()).
					Times(1)
			},
			input: createOrderTestInput{
				order: nil,
			},
			expected: createOrderTestExpected{
				order: nil,
				err:   entity.ErrInvalidData,
			},
		},
		{
			desc: "InvalidOrder_MissingPayment",
			setup: func() *entity.Order {
				order := generateFakeOrder()
				order.Payment = nil
				return order
			},
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				_ *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order validation failed", gomock.Any()).
					Times(1)
			},
			input: createOrderTestInput{
				order: nil,
			},
			expected: createOrderTestExpected{
				order: nil,
				err:   entity.ErrInvalidData,
			},
		},
		{
			desc: "InvalidOrder_EmptyItems",
			setup: func() *entity.Order {
				order := generateFakeOrder()
				order.Items = []*entity.Item{}
				return order
			},
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				_ *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order validation failed", gomock.Any()).
					Times(1)
			},
			input: createOrderTestInput{
				order: nil,
			},
			expected: createOrderTestExpected{
				order: nil,
				err:   entity.ErrInvalidData,
			},
		},
		{
			desc: "InvalidOrder_InvalidUID",
			setup: func() *entity.Order {
				order := generateFakeOrder()
				order.OrderUID = uuid.Nil
				return order
			},
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				_ *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order validation failed", gomock.Any()).
					Times(1)
			},
			input: createOrderTestInput{
				order: nil,
			},
			expected: createOrderTestExpected{
				order: nil,
				err:   entity.ErrInvalidData,
			},
		},
		{
			desc:  "TransactionError",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				txManager *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				_ *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				txManager.EXPECT().ExecuteInTransaction(
					ctx, "CreateOrder", gomock.Any(),
				).Return(errors.New("transaction error")).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order creation failed", gomock.Any()).
					Times(1)
			},
			input: createOrderTestInput{order: nil},
			expected: createOrderTestExpected{
				order: nil,
				err:   errors.New("transaction error"),
			},
		},
		{
			desc:  "SlowOperationLogging",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				paymentRepo *mock_repository.MockPaymentRepository,
				itemRepo *mock_repository.MockItemRepository,
				txManager *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				orderRepo.EXPECT().GetByOrderUID(ctx, order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				txManager.EXPECT().ExecuteInTransaction(
					ctx, "CreateOrder", gomock.Any(),
				).DoAndReturn(func(
					_ context.Context,
					_ string,
					txFunc func(postgres.QueryExecuter) error,
				) error {
					time.Sleep(300 * time.Millisecond)
					return txFunc(nil)
				}).Times(1)

				orderRepo.EXPECT().Create(ctx, nil, gomock.Eq(order)).
					Return(order, nil).Times(1)

				deliveryRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Delivery)).
					Return(order.Delivery, nil).Times(1)

				paymentRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Payment)).
					Return(order.Payment, nil).Times(1)

				itemRepo.EXPECT().Create(
					ctx, nil, gomock.Eq(order.OrderUID), gomock.Eq(order.Items),
				).Return(nil).Times(1)

				cache.EXPECT().Put(order.OrderUID, gomock.Eq(order), gomock.Any()).Times(1)

				logger.EXPECT().
					LogAttrs(gomock.Any(), gomock.Any(), "slow service operation", gomock.Any()).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order created successfully", gomock.Any()).
					Times(1)
			},
			input: createOrderTestInput{
				order: nil,
			},
			expected: createOrderTestExpected{
				order: nil,
				err:   nil,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			order := tc.setup()
			tc.input.order = order

			orderRepo := mock_repository.NewMockOrderRepository(ctrl)
			deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
			paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
			itemRepo := mock_repository.NewMockItemRepository(ctrl)
			txManager := mock_transaction.NewMockManager(ctrl)
			logger := mock_logger.NewMockLogger(ctrl)
			cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

			cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()

			tc.mocks(
				orderRepo,
				deliveryRepo,
				paymentRepo,
				itemRepo,
				txManager,
				logger,
				cache,
				order,
			)

			s := service.NewOrderService(
				deliveryRepo,
				itemRepo,
				orderRepo,
				paymentRepo,
				txManager,
				logger,
				cache,
				time.Minute*5,
			)

			resultOrder, err := s.CreateOrder(context.Background(), tc.input.order)

			if tc.expected.err != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tc.expected.err)
				}

				if tc.desc == "TransactionError" {
					if err.Error() != "transaction error" {
						t.Fatalf(
							"expected 'transaction error', got %q",
							err.Error(),
						)
					}
				} else if !errors.Is(err, tc.expected.err) {
					t.Fatalf("expected error to contain %v, got %v", tc.expected.err, err)
				}

				if resultOrder != nil {
					t.Error("expected nil order on error, got non-nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if resultOrder == nil {
				t.Fatal("expected non-nil order on success")
			}
		})
	}
}

type getOrderTestInput struct {
	orderUID uuid.UUID
}

type getOrderTestExpected struct {
	order *entity.Order
	err   error
}

func TestOrderService_GetOrder(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	testCases := []struct {
		desc  string
		setup func() *entity.Order
		mocks func(
			orderRepo *mock_repository.MockOrderRepository,
			deliveryRepo *mock_repository.MockDeliveryRepository,
			paymentRepo *mock_repository.MockPaymentRepository,
			itemRepo *mock_repository.MockItemRepository,
			txManager *mock_transaction.MockManager,
			logger *mock_logger.MockLogger,
			cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
			order *entity.Order,
		)
		input    getOrderTestInput
		expected getOrderTestExpected
	}{
		{
			desc:  "FromCache",
			setup: generateFakeOrder,
			mocks: func(
				_ *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "get order requested", gomock.Any()).
					Times(1)

				cache.EXPECT().Get(order.OrderUID).
					Return(order, true).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order served from cache", gomock.Any()).
					Times(1)
			},
			input: func() getOrderTestInput {
				return getOrderTestInput{orderUID: uuid.Nil}
			}(),
			expected: getOrderTestExpected{
				order: nil,
				err:   nil,
			},
		},
		{
			desc:  "FromDatabase",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				paymentRepo *mock_repository.MockPaymentRepository,
				itemRepo *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "get order requested", gomock.Any()).
					Times(1)

				cache.EXPECT().Get(order.OrderUID).
					Return(nil, false).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "cache miss", gomock.Any()).
					Times(1)

				orderRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(order, nil).Times(1)
				deliveryRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(order.Delivery, nil).Times(1)
				paymentRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(order.Payment, nil).Times(1)
				itemRepo.EXPECT().GetListByOrderUID(gomock.Any(), order.OrderUID).
					Return(order.Items, nil).Times(1)

				cache.EXPECT().Put(order.OrderUID, gomock.Eq(order), gomock.Any()).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order served from database", gomock.Any()).
					Times(1)
			},
			input: func() getOrderTestInput {
				return getOrderTestInput{orderUID: uuid.Nil}
			}(),
			expected: getOrderTestExpected{
				order: nil,
				err:   nil,
			},
		},
		{
			desc: "IncompleteOrder_SkipCache",
			setup: func() *entity.Order {
				order := generateFakeOrder()
				order.Delivery = nil
				return order
			},
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				paymentRepo *mock_repository.MockPaymentRepository,
				itemRepo *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "get order requested", gomock.Any()).
					Times(1)

				cache.EXPECT().Get(order.OrderUID).
					Return(nil, false).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "cache miss", gomock.Any()).
					Times(1)

				orderRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(order, nil).Times(1)

				deliveryRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				paymentRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(order.Payment, nil).Times(1)

				itemRepo.EXPECT().GetListByOrderUID(gomock.Any(), order.OrderUID).
					Return(order.Items, nil).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "failed to get order from database", gomock.Any()).
					Times(1)
			},
			input: func() getOrderTestInput {
				return getOrderTestInput{orderUID: uuid.Nil}
			}(),
			expected: getOrderTestExpected{
				order: nil,
				err:   entity.ErrDataNotFound,
			},
		},
		{
			desc:  "OrderNotFound",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "get order requested", gomock.Any()).
					Times(1)

				cache.EXPECT().Get(order.OrderUID).
					Return(nil, false).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "cache miss", gomock.Any()).
					Times(1)

				orderRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(nil, entity.ErrDataNotFound).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "failed to get order from database", gomock.Any()).
					Times(1)
			},
			input: func() getOrderTestInput {
				return getOrderTestInput{orderUID: uuid.Nil}
			}(),
			expected: getOrderTestExpected{
				order: nil,
				err:   entity.ErrDataNotFound,
			},
		},
		{
			desc:  "DatabaseError",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "get order requested", gomock.Any()).
					Times(1)

				cache.EXPECT().Get(order.OrderUID).
					Return(nil, false).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "cache miss", gomock.Any()).
					Times(1)

				orderRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(nil, errors.New("database error")).Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "failed to get order from database", gomock.Any()).
					Times(1)
			},
			input: func() getOrderTestInput {
				return getOrderTestInput{orderUID: uuid.Nil}
			}(),
			expected: getOrderTestExpected{
				order: nil,
				err:   errors.New("database error"),
			},
		},
		{
			desc:  "SlowGetOrder",
			setup: generateFakeOrder,
			mocks: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				paymentRepo *mock_repository.MockPaymentRepository,
				itemRepo *mock_repository.MockItemRepository,
				_ *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				cache *mock_cache.MockCache[uuid.UUID, *entity.Order],
				order *entity.Order,
			) {
				logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

				logger.EXPECT().
					LogAttrs(gomock.Any(), gomock.Any(), "get order requested", gomock.Any()).
					Times(1)

				cache.EXPECT().Get(order.OrderUID).
					Return(nil, false).Times(1)

				logger.EXPECT().
					LogAttrs(gomock.Any(), gomock.Any(), "cache miss", gomock.Any()).
					Times(1)

				orderRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(order, nil).Times(1)

				deliveryRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					DoAndReturn(func(_ context.Context, _ uuid.UUID) (*entity.Delivery, error) {
						time.Sleep(600 * time.Millisecond)
						return order.Delivery, nil
					}).
					Times(1)

				paymentRepo.EXPECT().GetByOrderUID(gomock.Any(), order.OrderUID).
					Return(order.Payment, nil).Times(1)

				itemRepo.EXPECT().GetListByOrderUID(gomock.Any(), order.OrderUID).
					Return(order.Items, nil).Times(1)

				cache.EXPECT().Put(order.OrderUID, gomock.Eq(order), gomock.Any()).Times(1)

				logger.EXPECT().
					LogAttrs(gomock.Any(), gomock.Any(), "slow service operation", gomock.Any()).
					Times(1)

				logger.EXPECT().
					LogAttrs(gomock.Any(), gomock.Any(), "order served from database", gomock.Any()).
					Times(1)
			},
			input: func() getOrderTestInput {
				return getOrderTestInput{orderUID: uuid.Nil}
			}(),
			expected: getOrderTestExpected{
				order: nil,
				err:   nil,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			order := tc.setup()
			tc.input.orderUID = order.OrderUID

			orderRepo := mock_repository.NewMockOrderRepository(ctrl)
			deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
			paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
			itemRepo := mock_repository.NewMockItemRepository(ctrl)
			txManager := mock_transaction.NewMockManager(ctrl)
			logger := mock_logger.NewMockLogger(ctrl)
			cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

			cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()

			tc.mocks(
				orderRepo,
				deliveryRepo,
				paymentRepo,
				itemRepo,
				txManager,
				logger,
				cache,
				order,
			)

			s := service.NewOrderService(
				deliveryRepo,
				itemRepo,
				orderRepo,
				paymentRepo,
				txManager,
				logger,
				cache,
				time.Minute*5,
			)

			resultOrder, err := s.GetOrder(context.Background(), tc.input.orderUID)

			if tc.expected.err != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tc.expected.err)
				}
				if err.Error() != tc.expected.err.Error() {
					t.Fatalf("expected error %q, got %q", tc.expected.err.Error(), err.Error())
				}
				if resultOrder != nil {
					t.Error("expected nil order on error, got non-nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if resultOrder == nil {
				t.Fatal("expected non-nil order on success")
			}
		})
	}
}

func TestNewOrderService_OnEvictedCallback(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	orderRepo := mock_repository.NewMockOrderRepository(ctrl)
	deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
	paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
	itemRepo := mock_repository.NewMockItemRepository(ctrl)
	txManager := mock_transaction.NewMockManager(ctrl)
	logger := mock_logger.NewMockLogger(ctrl)
	cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

	var evictedCb func(key uuid.UUID, value *entity.Order)

	cache.EXPECT().
		SetOnEvicted(gomock.Any()).
		Do(func(fn func(uuid.UUID, *entity.Order)) {
			evictedCb = fn
		}).
		Times(1)

	logger.EXPECT().
		Infow("cache eviction", gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
		Times(1)

	_ = service.NewOrderService(
		deliveryRepo,
		itemRepo,
		orderRepo,
		paymentRepo,
		txManager,
		logger,
		cache,
		time.Minute,
	)

	if evictedCb == nil {
		t.Fatal("SetOnEvicted callback was not registered")
	}
	evictedCb(uuid.New(), &entity.Order{})
}

func TestOrderService_CreateOrder_CheckDuplicateError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dbErr := errors.New("db error")

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	order := generateFakeOrder()

	orderRepo := mock_repository.NewMockOrderRepository(ctrl)
	deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
	paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
	itemRepo := mock_repository.NewMockItemRepository(ctrl)
	txManager := mock_transaction.NewMockManager(ctrl)
	logger := mock_logger.NewMockLogger(ctrl)
	cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

	cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()
	logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

	orderRepo.EXPECT().
		GetByOrderUID(ctx, order.OrderUID).
		Return(nil, dbErr).
		Times(1)

	s := service.NewOrderService(
		deliveryRepo,
		itemRepo,
		orderRepo,
		paymentRepo,
		txManager,
		logger,
		cache,
		time.Minute,
	)

	res, err := s.CreateOrder(ctx, order)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected wrapped db error, got %v", err)
	}
	if res != nil {
		t.Fatalf("expected nil order, got %v", res)
	}
}

func TestOrderService_CreateOrder_TxRepoErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dbErr := errors.New("repo create error")

	testCases := []struct {
		desc  string
		setup func(
			orderRepo *mock_repository.MockOrderRepository,
			deliveryRepo *mock_repository.MockDeliveryRepository,
			paymentRepo *mock_repository.MockPaymentRepository,
			itemRepo *mock_repository.MockItemRepository,
			txManager *mock_transaction.MockManager,
			logger *mock_logger.MockLogger,
			order *entity.Order,
		)
	}{
		{
			desc: "OrderRepoCreateError",
			setup: func(
				orderRepo *mock_repository.MockOrderRepository,
				_ *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				txManager *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				order *entity.Order,
			) {
				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				txManager.EXPECT().
					ExecuteInTransaction(ctx, "CreateOrder", gomock.Any()).
					DoAndReturn(func(
						_ context.Context,
						_ string,
						txFunc func(postgres.QueryExecuter) error,
					) error {
						return txFunc(nil)
					}).
					Times(1)

				orderRepo.EXPECT().
					Create(ctx, nil, gomock.Eq(order)).
					Return(nil, dbErr).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order creation failed", gomock.Any()).
					Times(1)
			},
		},
		{
			desc: "DeliveryRepoCreateError",
			setup: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				_ *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				txManager *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				order *entity.Order,
			) {
				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				txManager.EXPECT().
					ExecuteInTransaction(ctx, "CreateOrder", gomock.Any()).
					DoAndReturn(func(
						_ context.Context,
						_ string,
						txFunc func(postgres.QueryExecuter) error,
					) error {
						return txFunc(nil)
					}).
					Times(1)

				orderRepo.EXPECT().
					Create(ctx, nil, gomock.Eq(order)).
					Return(order, nil).
					Times(1)

				deliveryRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Delivery)).
					Return(nil, dbErr).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order creation failed", gomock.Any()).
					Times(1)
			},
		},
		{
			desc: "PaymentRepoCreateError",
			setup: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				paymentRepo *mock_repository.MockPaymentRepository,
				_ *mock_repository.MockItemRepository,
				txManager *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				order *entity.Order,
			) {
				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				txManager.EXPECT().
					ExecuteInTransaction(ctx, "CreateOrder", gomock.Any()).
					DoAndReturn(func(
						_ context.Context,
						_ string,
						txFunc func(postgres.QueryExecuter) error,
					) error {
						return txFunc(nil)
					}).
					Times(1)

				orderRepo.EXPECT().
					Create(ctx, nil, gomock.Eq(order)).
					Return(order, nil).
					Times(1)

				deliveryRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Delivery)).
					Return(order.Delivery, nil).
					Times(1)

				paymentRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Payment)).
					Return(nil, dbErr).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order creation failed", gomock.Any()).
					Times(1)
			},
		},
		{
			desc: "ItemRepoCreateError",
			setup: func(
				orderRepo *mock_repository.MockOrderRepository,
				deliveryRepo *mock_repository.MockDeliveryRepository,
				paymentRepo *mock_repository.MockPaymentRepository,
				itemRepo *mock_repository.MockItemRepository,
				txManager *mock_transaction.MockManager,
				logger *mock_logger.MockLogger,
				order *entity.Order,
			) {
				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "create order started", gomock.Any()).
					Times(1)

				txManager.EXPECT().
					ExecuteInTransaction(ctx, "CreateOrder", gomock.Any()).
					DoAndReturn(func(
						_ context.Context,
						_ string,
						txFunc func(postgres.QueryExecuter) error,
					) error {
						return txFunc(nil)
					}).
					Times(1)

				orderRepo.EXPECT().
					Create(ctx, nil, gomock.Eq(order)).
					Return(order, nil).
					Times(1)

				deliveryRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Delivery)).
					Return(order.Delivery, nil).
					Times(1)

				paymentRepo.EXPECT().
					Create(ctx, nil, order.OrderUID, gomock.Eq(order.Payment)).
					Return(order.Payment, nil).
					Times(1)

				itemRepo.EXPECT().
					Create(ctx, nil, gomock.Eq(order.OrderUID), gomock.Eq(order.Items)).
					Return(dbErr).
					Times(1)

				logger.EXPECT().
					LogAttrs(ctx, gomock.Any(), "order creation failed", gomock.Any()).
					Times(1)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			order := generateFakeOrder()

			orderRepo := mock_repository.NewMockOrderRepository(ctrl)
			deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
			paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
			itemRepo := mock_repository.NewMockItemRepository(ctrl)
			txManager := mock_transaction.NewMockManager(ctrl)
			logger := mock_logger.NewMockLogger(ctrl)
			cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

			cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()
			logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

			orderRepo.EXPECT().
				GetByOrderUID(ctx, order.OrderUID).
				Return(nil, entity.ErrDataNotFound).
				Times(1)

			tc.setup(
				orderRepo,
				deliveryRepo,
				paymentRepo,
				itemRepo,
				txManager,
				logger,
				order,
			)

			s := service.NewOrderService(
				deliveryRepo,
				itemRepo,
				orderRepo,
				paymentRepo,
				txManager,
				logger,
				cache,
				time.Minute,
			)

			res, err := s.CreateOrder(ctx, order)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if res != nil {
				t.Fatalf("expected nil order, got %v", res)
			}
		})
	}
}

func TestOrderService_GetOrder_ExtraBranches(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("IncompleteOrderInCache", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		order := generateFakeOrder()
		incomplete := *order
		incomplete.Delivery = nil

		orderRepo := mock_repository.NewMockOrderRepository(ctrl)
		deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
		paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
		itemRepo := mock_repository.NewMockItemRepository(ctrl)
		txManager := mock_transaction.NewMockManager(ctrl)
		logger := mock_logger.NewMockLogger(ctrl)
		cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

		cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()
		logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "get order requested", gomock.Any()).
			Times(1)

		cache.EXPECT().Get(order.OrderUID).
			Return(&incomplete, true).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "cache contains incomplete order, fetching from DB", gomock.Any()).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "cache miss", gomock.Any()).
			Times(1)

		orderRepo.EXPECT().
			GetByOrderUID(gomock.Any(), order.OrderUID).
			Return(order, nil).
			Times(1)

		deliveryRepo.EXPECT().
			GetByOrderUID(gomock.Any(), order.OrderUID).
			Return(order.Delivery, nil).
			Times(1)

		paymentRepo.EXPECT().
			GetByOrderUID(gomock.Any(), order.OrderUID).
			Return(order.Payment, nil).
			Times(1)

		itemRepo.EXPECT().
			GetListByOrderUID(gomock.Any(), order.OrderUID).
			Return(order.Items, nil).
			Times(1)

		cache.EXPECT().
			Put(order.OrderUID, gomock.Eq(order), gomock.Any()).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "order served from database", gomock.Any()).
			Times(1)

		s := service.NewOrderService(
			deliveryRepo,
			itemRepo,
			orderRepo,
			paymentRepo,
			txManager,
			logger,
			cache,
			time.Minute,
		)

		res, err := s.GetOrder(ctx, order.OrderUID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res == nil {
			t.Fatal("expected non-nil order")
		}
	})

	t.Run("ComponentRepositoryError", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		order := generateFakeOrder()

		orderRepo := mock_repository.NewMockOrderRepository(ctrl)
		deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
		paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
		itemRepo := mock_repository.NewMockItemRepository(ctrl)
		txManager := mock_transaction.NewMockManager(ctrl)
		logger := mock_logger.NewMockLogger(ctrl)
		cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

		cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()
		logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "get order requested", gomock.Any()).
			Times(1)

		cache.EXPECT().Get(order.OrderUID).
			Return(nil, false).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "cache miss", gomock.Any()).
			Times(1)

		orderRepo.EXPECT().
			GetByOrderUID(gomock.Any(), order.OrderUID).
			Return(order, nil).
			Times(1)

		deliveryRepo.EXPECT().
			GetByOrderUID(gomock.Any(), order.OrderUID).
			Return(nil, errors.New("delivery db error")).
			Times(1)

		paymentRepo.EXPECT().
			GetByOrderUID(gomock.Any(), order.OrderUID).
			Return(order.Payment, nil).
			Times(1)

		itemRepo.EXPECT().
			GetListByOrderUID(gomock.Any(), order.OrderUID).
			Return(order.Items, nil).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "failed to get order from database", gomock.Any()).
			Times(1)

		s := service.NewOrderService(
			deliveryRepo,
			itemRepo,
			orderRepo,
			paymentRepo,
			txManager,
			logger,
			cache,
			time.Minute,
		)

		res, err := s.GetOrder(ctx, order.OrderUID)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if res != nil {
			t.Fatalf("expected nil order, got %v", res)
		}
	})
}

func TestOrderService_RestoreCache(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("GetAllUIDsError", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		orderRepo := mock_repository.NewMockOrderRepository(ctrl)
		deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
		paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
		itemRepo := mock_repository.NewMockItemRepository(ctrl)
		txManager := mock_transaction.NewMockManager(ctrl)
		logger := mock_logger.NewMockLogger(ctrl)
		cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

		cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()
		logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "starting cache restoration from database", gomock.Any()).
			Times(1)

		orderRepo.EXPECT().
			GetAllOrderUIDs(gomock.Any()).
			Return(nil, errors.New("get all uids error")).
			Times(1)

		s := service.NewOrderService(
			deliveryRepo,
			itemRepo,
			orderRepo,
			paymentRepo,
			txManager,
			logger,
			cache,
			time.Minute,
		)

		if err := s.RestoreCache(ctx); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("EmptyDB", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		orderRepo := mock_repository.NewMockOrderRepository(ctrl)
		deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
		paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
		itemRepo := mock_repository.NewMockItemRepository(ctrl)
		txManager := mock_transaction.NewMockManager(ctrl)
		logger := mock_logger.NewMockLogger(ctrl)
		cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

		cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()
		logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "starting cache restoration from database", gomock.Any()).
			Times(1)

		orderRepo.EXPECT().
			GetAllOrderUIDs(gomock.Any()).
			Return([]uuid.UUID{}, nil).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "no orders in database to restore cache", gomock.Any()).
			Times(1)

		s := service.NewOrderService(
			deliveryRepo,
			itemRepo,
			orderRepo,
			paymentRepo,
			txManager,
			logger,
			cache,
			time.Minute,
		)

		if err := s.RestoreCache(ctx); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("RestoreFullAndSkipFailed", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		fullOrder := generateFakeOrder()
		failedUID := uuid.New()

		orderRepo := mock_repository.NewMockOrderRepository(ctrl)
		deliveryRepo := mock_repository.NewMockDeliveryRepository(ctrl)
		paymentRepo := mock_repository.NewMockPaymentRepository(ctrl)
		itemRepo := mock_repository.NewMockItemRepository(ctrl)
		txManager := mock_transaction.NewMockManager(ctrl)
		logger := mock_logger.NewMockLogger(ctrl)
		cache := mock_cache.NewMockCache[uuid.UUID, *entity.Order](ctrl)

		cache.EXPECT().SetOnEvicted(gomock.Any()).AnyTimes()
		logger.EXPECT().Ctx(gomock.Any()).Return(logger).AnyTimes()

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "starting cache restoration from database", gomock.Any()).
			Times(1)

		orderRepo.EXPECT().
			GetAllOrderUIDs(gomock.Any()).
			Return([]uuid.UUID{fullOrder.OrderUID, failedUID}, nil).
			Times(1)

		orderRepo.EXPECT().
			GetByOrderUID(gomock.Any(), fullOrder.OrderUID).
			Return(fullOrder, nil).
			Times(1)

		deliveryRepo.EXPECT().
			GetByOrderUID(gomock.Any(), fullOrder.OrderUID).
			Return(fullOrder.Delivery, nil).
			Times(1)

		paymentRepo.EXPECT().
			GetByOrderUID(gomock.Any(), fullOrder.OrderUID).
			Return(fullOrder.Payment, nil).
			Times(1)

		itemRepo.EXPECT().
			GetListByOrderUID(gomock.Any(), fullOrder.OrderUID).
			Return(fullOrder.Items, nil).
			Times(1)

		cache.EXPECT().
			Put(fullOrder.OrderUID, gomock.Eq(fullOrder), time.Minute).
			Times(1)

		orderRepo.EXPECT().
			GetByOrderUID(gomock.Any(), failedUID).
			Return(nil, errors.New("fetch error")).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "failed to fetch order for cache restoration", gomock.Any()).
			Times(1)

		logger.EXPECT().
			LogAttrs(ctx, gomock.Any(), "cache restoration finished", gomock.Any()).
			Times(1)

		s := service.NewOrderService(
			deliveryRepo,
			itemRepo,
			orderRepo,
			paymentRepo,
			txManager,
			logger,
			cache,
			time.Minute,
		)

		if err := s.RestoreCache(ctx); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
