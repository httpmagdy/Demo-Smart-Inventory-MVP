# Demo Smart Inventory MVP

This repository is the generated project workspace for `Demo-Smart-Inventory-MVP`.

## Current Repository State

At the time of writing, this checkout only contains Git metadata. The application scaffold expected from `devops.generated_project_bootstrap` is not present yet, so there are no source files, dependency manifests, or checked-in environment templates to document.

That matters for local setup:

- there is no installable app yet
- there are no repository-defined environment variable names yet
- there is no project test runner wired into the repo yet

The commands below are written to be safe in the current state and to become actionable as soon as the bootstrap task materializes the project files.

## Local Setup

Clone the repository and enter the workspace:

```sh
git clone https://github.com/httpmagdy/Demo-Smart-Inventory-MVP.git
cd Demo-Smart-Inventory-MVP
```

Confirm whether the generated project scaffold is present:

```sh
find . -maxdepth 2 -type f | sort
```

Install dependencies after the bootstrap task adds a manifest:

```sh
if [ -f pnpm-lock.yaml ]; then
  pnpm install
elif [ -f package-lock.json ]; then
  npm install
elif [ -f yarn.lock ]; then
  yarn install
elif [ -f requirements.txt ]; then
  python3 -m venv .venv
  . .venv/bin/activate
  pip install -r requirements.txt
elif [ -f go.mod ]; then
  go mod download
else
  echo "No supported dependency manifest found yet. Wait for devops.generated_project_bootstrap."
fi
```

## Environment Variables

This repository does not currently contain `.env.example`, `.env.test`, or any other checked-in environment template. Until the bootstrap task introduces those files:

- do not commit secrets
- keep local secrets only in untracked `.env`-style files
- add non-secret defaults and placeholder values to `.env.example`
- document new variable names in this README only after they exist in the repo

Once a template exists, create the local environment file with:

```sh
if [ -f .env.example ] && [ ! -f .env ]; then
  cp .env.example .env
else
  echo ".env.example is not available yet or .env already exists."
fi
```

## Test Commands

Run the project test suite after the bootstrap task adds code and a test runner:

```sh
if [ -f pnpm-lock.yaml ]; then
  pnpm test
elif [ -f package.json ]; then
  npm test
elif [ -f pyproject.toml ] || [ -f requirements.txt ] || [ -d tests ]; then
  pytest
elif [ -f go.mod ]; then
  go test ./...
else
  echo "No project test command is available yet. Wait for the generated project scaffold."
fi
```

Recommended pre-change validation for the current empty state:

```sh
git status --short
find . -maxdepth 2 -type f | sort
```

## Implementation Workflow

Use this workflow once the generated application files are present:

1. Pull or materialize the generated project scaffold into this repository.
2. Copy `.env.example` to `.env` and fill in local values without committing secrets.
3. Install dependencies using the manifest-specific setup command above.
4. Run the test command for the detected stack before making changes.
5. Implement the smallest production-quality change needed for the task.
6. Run the same test command again before handing the workspace back for review.
7. Update this README with exact stack-specific setup, environment variable names, and developer commands once those files exist in the repo.

## Maintenance Note

This README is intentionally conservative. It documents only what can be verified from the current repository state and avoids guessing the final tech stack before the bootstrap task lands.
