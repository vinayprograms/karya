.PHONY: all clean build install install-plugins

all: build

# Let Go track shared packages and embedded assets, not just main.go.
build:
	mkdir -p bin
	go build -o bin/ ./cmd/...

install:
	go install ./cmd/...

install-plugins:
	@set -e; \
	for candidate in "$$VISUAL" "$$EDITOR" nvim vim; do \
		executable=$${candidate%%[[:space:]]*}; \
		editor=$${executable##*/}; \
		case "$$editor" in nvim|vim) ;; *) continue ;; esac; \
		if command -v "$$executable" >/dev/null 2>&1; then break; fi; \
		editor=; \
	done; \
	case "$$editor" in \
		nvim) root="$${XDG_DATA_HOME:-$$HOME/.local/share}/$${NVIM_APPNAME:-nvim}/site" ;; \
		vim) root="$$HOME/.vim" ;; \
		*) echo 'Error: neither Neovim (nvim) nor Vim (vim) is installed' >&2; exit 1 ;; \
	esac; \
	directory="$$root/pack/plugins/start"; \
	destination="$$directory/karya.vim"; \
	mkdir -p "$$directory"; \
	if [ -L "$$destination" ]; then \
		rm "$$destination"; \
	elif [ -e "$$destination" ]; then \
		printf 'Error: refusing to replace %s\n' "$$destination" >&2; exit 1; \
	fi; \
	ln -s "$(CURDIR)/editors/vim" "$$destination"; \
	printf 'Installed Karya plugin for %s at %s\n' "$$editor" "$$destination"

clean:
	rm -rf bin
