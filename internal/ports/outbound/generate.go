package ports

//go:generate mockgen -package=mocks -destination=../../mocks/outbound_mock.go github.com/alvarolucio2007/vendora/internal/ports/outbound UserRepository,OrderRepository,ProductRepository,Hasher,Authenticator,EventPublisher,PaymentRepository,PaymentGateway,StockReleaseRepository,DLQPublisher
