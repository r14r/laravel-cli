# laravel-cli

Laravel remote deployment utility written in Go. Supports Rsync and secure SFTP transport.

## Development Setup

We use Go (1.27+) and `just` to manage workflows.

```bash
just build
```

## Running the CLI

Run locally from source without installation:

```bash
just run --version
just run --deploy --domain your-domain.com --env prod --sandbox
```
