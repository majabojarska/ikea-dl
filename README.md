# ikea-dl

## IKEA GLB downloader

This repository includes a clean-room Go utility for extracting the 3D model URL
from an IKEA product page and downloading its GLB. IKEA's model URL points to a
fully authored GLB: the mesh, PBR materials, colors, normal maps, and
metallic/roughness maps are embedded in the file, so no separate material
download or conversion step is required:

```sh
go run ./cmd/ikea-dl glb -o mittzon.glb \
  'https://www.ikea.com/pl/pl/p/mittzon-biurko-z-regulacja-wysokosci-elektryczny-bialy-s99527569/'
```
Use `--decompress` to decode `KHR_draco_mesh_compression` into ordinary glTF
accessors, equivalent to the decompression performed by glTF-Transform. This
preserves the embedded materials and textures:

```sh
go run ./cmd/ikea-dl glb --decompress -o mittzon-uncompressed.glb URL
```

The Draco binding requires a CGO toolchain.

## Development

Install the Git hooks from the `ikea-dl` directory:

```sh
cd ikea-dl
LEFTHOOK_CONFIG="$PWD/lefthook.yml" lefthook install
```

The pre-commit hook formats staged Go files and runs golangci-lint.

## Shell completion

The Cobra-generated `completion` command supports Bash, Zsh, Fish, and
PowerShell:

```sh
# Bash
ikea-dl completion bash > ~/.local/share/bash-completion/completions/ikea-dl

# Zsh
ikea-dl completion zsh > "${fpath[1]}/_ikea-dl"

# Fish
ikea-dl completion fish > ~/.config/fish/completions/ikea-dl.fish

# PowerShell
ikea-dl completion powershell | Out-String | Invoke-Expression
```
