BINDIR := bin
# CGO tắt -> binary tĩnh, không cần thư viện hệ thống, cross-compile dễ
export CGO_ENABLED := 0

# Phiên bản agent gắn vào binary lúc build (CI truyền VERSION=<tag>).
VERSION ?= dev
AGENT_LDFLAGS := -ldflags "-X main.agentVersion=$(VERSION)"

# Các nền tảng đích: Windows, Ubuntu(Linux), macOS Intel(amd64) + Apple Silicon(arm64)
PLATFORMS := windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: all server agent run-server clean release pkg deb

all: server agent

server:
	go build -o $(BINDIR)/server ./cmd/server

agent:
	go build $(AGENT_LDFLAGS) -o $(BINDIR)/agent ./cmd/agent

run-server: server
	$(BINDIR)/server

# Biên dịch server + agent cho tất cả nền tảng vào bin/release/
release:
	@mkdir -p $(BINDIR)/release
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=""; [ "$$os" = "windows" ] && ext=".exe"; \
		echo "→ $$os/$$arch (agent v$(VERSION))"; \
		GOOS=$$os GOARCH=$$arch go build $(AGENT_LDFLAGS) -o $(BINDIR)/release/agent-$$os-$$arch$$ext ./cmd/agent || exit 1; \
		GOOS=$$os GOARCH=$$arch go build -o $(BINDIR)/release/server-$$os-$$arch$$ext ./cmd/server || exit 1; \
	done
	@echo "Xong. Xem: $(BINDIR)/release/"

# Tạo bản cài .pkg cho macOS (cần SERVER=...). VD: make pkg SERVER=http://192.168.1.10:8080
pkg:
	@[ -n "$(SERVER)" ] || { echo "Thiếu SERVER. VD: make pkg SERVER=http://192.168.1.10:8080"; exit 1; }
	packaging/build-pkg.sh "$(SERVER)" "$(TOKEN)"

# Tạo bản cài .deb cho Ubuntu (cần SERVER=..., chạy trên Linux). VD: make deb SERVER=http://... ARCH=amd64
deb:
	@[ -n "$(SERVER)" ] || { echo "Thiếu SERVER. VD: make deb SERVER=http://192.168.1.10:8080"; exit 1; }
	packaging/build-deb.sh "$(SERVER)" "$(or $(ARCH),amd64)" "$(TOKEN)"

clean:
	rm -rf $(BINDIR)
