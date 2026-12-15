.PHONY: up down build logs clean ps tidy

up:
	docker compose up --build

down:
	docker compose down

build:
	docker compose build

logs:
	docker compose logs -f

ps:
	docker compose ps

clean:
	docker compose down -v --remove-orphans

tidy:
	cd gateway && go mod tidy
	cd services/user-service && go mod tidy
	cd services/catalog-service && go mod tidy
	cd services/cart-service && go mod tidy
	cd services/order-service && go mod tidy
	cd services/payment-service && go mod tidy
	cd services/review-service && go mod tidy
