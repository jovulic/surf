mod bws "bws/justfile"
mod img "img/justfile"
mod pxy "pxy/justfile"
mod tst "tst/justfile"

# List the available recipes.
default:
    @just --list

# Run the full containerized browser operational environment on port 8080.
run:
    just img run

# Launch an interactive debugging shell inside the container.
shell:
    just img shell

# Build the container streamable image.
build:
    just img build

# Push the container image to the registry.
push:
    just img push

# Run unit tests across all packages.
test *args="":
    just pxy test {{args}}

# Run all container integration tests (CIT).
cit suite="all":
    just tst test {{suite}}

# Run an Alloy model and write its receipt and solutions to .alloy/<name>/.
model name:
    alloy6 exec -f -o ".alloy/{{name}}" "doc/engineering/models/{{name}}.als"

# Run linters and static checks across all modules.
check:
    nixfmt --check flake.nix
    just bws check
    just img check
    just pxy check
    just tst check
    actionlint
    openspec validate --all --strict

alias lint := check

# Format all source files across the repository.
format:
    nixfmt flake.nix
    just bws format
    just img format
    just pxy format
    just tst format

alias fmt := format

# Clean build artifacts across all modules.
clean:
    just bws clean
    just img clean
    just pxy clean
