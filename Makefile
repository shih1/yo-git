.DEFAULT_GOAL := run

ADDR     ?= :3000
DATA_DIR ?= ./data

.PHONY: build install run test clean docker service-install service-status service-backup service-uninstall

build:
	go build -o bin/yo-git ./cmd/yo-git

install: build
	mkdir -p $(HOME)/.local/bin
	cp bin/yo-git $(HOME)/.local/bin/yo-git
	@echo "Installed yo-git to $(HOME)/.local/bin/yo-git"

run: build
	./bin/yo-git serve -addr "$(ADDR)" -data "$(DATA_DIR)"

test:
	go test -v ./...

clean:
	rm -rf bin

docker:
	docker compose up -d --build

service-install:
	./scripts/mac-server.sh install

service-status:
	./scripts/mac-server.sh status

service-backup:
	./scripts/mac-server.sh backup

service-uninstall:
	./scripts/mac-server.sh uninstall
