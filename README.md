# ikea-dl

Utility for downloading artifacts from the IKEA online store. Currently supports 3D model downloads.

![Two soyjaks excited about the downloaded IKEA furniture GLB model](./img/soyjaks.webp)

## Quick start

Install the latest version with Go:

```sh
go install github.com/majabojarska/ikea-dl/cmd/ikea-dl@latest
```

Or build and run from source:

```sh
go run ./cmd/ikea-dl --help
```

### GLB (3D models)

Use the `glb` subcommand to download the 3D model for any given product page (if available).

```sh
go run ./cmd/ikea-dl glb -o gulddragare.glb \
  'https://www.ikea.com/us/en/p/gulddragare-storage-combination-beige-with-6-doors-clear-glass-with-doors-s59612461/'
```

For CAD imports, you'll probably want an uncompressed GLB file.

Use `--decompress` to decode `KHR_draco_mesh_compression` into ordinary glTF
accessors, equivalent to the decompression performed by glTF-Transform. This
preserves the embedded materials and textures:

```sh
go run ./cmd/ikea-dl glb --decompress -o output-uncompressed.glb [URL]
```

Use `--approximate-color` when importing into tools that do not support
embedded textures. It adds sampled flat `baseColorFactor` values while keeping
the original textures:

```sh
go run ./cmd/ikea-dl glb --decompress --approximate-color [URL]
```

The Draco binding requires a CGO toolchain.

### Shell completion

The Cobra-generated `completion` command supports Bash, Zsh, Fish, and
PowerShell:

```sh
# Bash
ikea-dl completion bash > ~/.local/share/bash-completion/completions/ikea-dl

# Zsh (run these once)
mkdir -p ~/.zsh/completions
ikea-dl completion zsh > ~/.zsh/completions/_ikea-dl
printf '%s\n' 'fpath=(~/.zsh/completions $fpath)' >> ~/.zshrc
printf '%s\n' 'autoload -Uz compinit && compinit' >> ~/.zshrc

# Restart Zsh, or run:
source ~/.zshrc

# Fish
ikea-dl completion fish > ~/.config/fish/completions/ikea-dl.fish

# PowerShell
ikea-dl completion powershell | Out-String | Invoke-Expression
```

## Development

Install the Git hooks from the `ikea-dl` directory:

```sh
cd ikea-dl
lefthook install
```
