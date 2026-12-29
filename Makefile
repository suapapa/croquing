.PHONY: all build push lint progress sqlc migrate-up migrate-down migrate-status

TAG=latest
CR=icn.vultrcr.com/homincr1
IMAGE_TAG_BE=${CR}/croquing-backend:${TAG}
IMAGE_TAG_FE=${CR}/croquing-frontend:${TAG}
DB_PATH ?= ./data/croquing.db
MIGRATIONS_DIR = internal/db/migrations

all: lint push

build_be:
	docker buildx build --platform linux/amd64 -t ${IMAGE_TAG_BE} .

build_fe:
	docker buildx build --platform linux/amd64 \
	    --target prod \
		--build-arg VITE_API_BASE= \
	    -t ${IMAGE_TAG_FE} ./frontend

push: build_be build_fe
	docker push ${IMAGE_TAG_BE}
	docker push ${IMAGE_TAG_FE}

lint:
	golangci-lint run ./...

progress:
	go run ./scripts/update_progress

sqlc:
	sqlc generate

migrate-up:
	goose -dir ${MIGRATIONS_DIR} sqlite3 ${DB_PATH} up

migrate-down:
	goose -dir ${MIGRATIONS_DIR} sqlite3 ${DB_PATH} down

migrate-status:
	goose -dir ${MIGRATIONS_DIR} sqlite3 ${DB_PATH} status
