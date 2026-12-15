GO ?= go
FLAGS = -trimpath -buildvcs=false

.PHONY: all linux windows test
all: linux windows

linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(FLAGS) -ldflags="-s -w" -o dist/CGoTranslator-linux-x64 ./cmd/studio

windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build $(FLAGS) -ldflags="-s -w -H=windowsgui" -o dist/CGoTranslator-windows-x64.exe ./cmd/studio

test:
	$(GO) test ./...

# Optional, only after editing mark.svg. The COFF resource is checked in.
.PHONY: icon
icon:
	@set -e; temp=$$(mktemp -d); \
	convert -background none -density 576 cmd/studio/web/mark.svg -depth 8 -define icon:auto-resize=256,64,48,32,16 "$$temp/mark.ico"; \
	printf '1 ICON "mark.ico"\n' > "$$temp/icon.rc"; \
	llvm-windres-18 --target=pe-x86-64 --preprocessor=clang-18 --preprocessor-arg=-E --preprocessor-arg=-xc \
	  -I "$$temp" -i "$$temp/icon.rc" -o cmd/studio/icon_windows_amd64.syso -O coff; \
	rm -f "$$temp/mark.ico" "$$temp/icon.rc"; rmdir "$$temp"
