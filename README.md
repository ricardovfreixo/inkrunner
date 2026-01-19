# inkrunner

Personal content management system for creating articles and managing publication across multiple platforms.

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Prompt    │────▶│  inkrunner  │────▶│  Articles   │
│             │     │             │     │  + Versions │
└─────────────┘     └─────────────┘     └─────────────┘
                          │
                    ┌─────┴─────┐
                    │           │
                 Twitter   LinkedIn
                 Medium    Website
```

## Features

- **Calendar Dashboard** - Visual overview of articles by date with publish scheduling
- **Multi-Platform Versions** - Generate Twitter threads, LinkedIn posts, Medium articles from a single draft
- **Image Prompts** - Auto-generated prompts for article images with upload tracking
- **Article Editor** - Tabbed interface for editing all platform versions
- **Copy & Track** - One-click copy with publication tracking per platform
- **Website Publishing** - Direct file publishing to static site generators
- **Pipeline Generation** - AI-powered article creation using Claude Code and ralph (optional)

## Requirements

- Go 1.25+
- Node.js 18+ (for TailwindCSS)
- SQLite (embedded, no installation needed)

Optional (for pipeline feature):
- [Claude Code CLI](https://claude.ai/code)
- [ralph](https://github.com/ricardovfreixo/go-ralph)

## Quick Start

```bash
# Clone the repository
git clone https://github.com/yourusername/inkrunner.git
cd inkrunner

# Install dependencies
npm install
go mod download

# Configure environment
cp .env.example .env
# Edit .env: set ADMIN_PASSWORD

# Build and run
make dev
```

Open http://localhost:9080 and login with username `admin` and your configured password.

## Configuration

Create a `.env` file:

```env
# Required
ADMIN_PASSWORD=your-secure-password

# Optional
PORT=9080
DATABASE_PATH=inkrunner.db
RESEARCH_DIR=research
TEMPLATES_DIR=internal/templates
SESSION_SECRET=random-32-char-string
WEBSITE_PATH=/path/to/your/static/site
PIPELINE_DIR=.pipeline
```

## Project Structure

```
inkrunner/
├── cmd/server/          # Application entry point
├── internal/
│   ├── auth/            # Authentication & sessions
│   ├── database/        # SQLite setup & migrations
│   ├── handlers/        # HTTP handlers
│   ├── models/          # Data models
│   ├── pipeline/        # Article generation pipeline
│   ├── prompts/         # Image prompt generation
│   ├── research/        # Research directory management
│   ├── seed/            # Database seeding
│   ├── templates/       # HTML templates
│   └── website/         # Static site publishing
├── web/
│   └── static/css/      # TailwindCSS output
├── research/            # Article content (git-ignored)
└── docs/                # Documentation
```

## Research Directory

Articles are stored in a date-based structure:

```
research/
└── 2026/
    └── 01/
        └── 19/
            └── my-article/
                ├── manifest.md
                ├── wip/
                │   ├── draft.md
                │   ├── twitter.md
                │   ├── linkedin.md
                │   └── medium.md
                ├── media/
                └── images/
```

## Make Commands

| Command | Description |
|---------|-------------|
| `make dev` | Run with hot reload (Go + CSS) |
| `make build` | Build production binary |
| `make run` | Build and run |
| `make test` | Run tests |
| `make css` | Build TailwindCSS |
| `make clean` | Remove build artifacts |

## Tech Stack

- **Backend**: Go 1.25, Gin web framework
- **Database**: SQLite (modernc.org/sqlite - pure Go)
- **Frontend**: HTMX, TailwindCSS
- **Sessions**: gorilla/sessions
- **Markdown**: goldmark

## Publishing Workflow

| Platform | Method |
|----------|--------|
| Website | Automated file write to configured path |
| Twitter | Manual copy/paste with tracking |
| LinkedIn | Manual copy/paste with tracking |
| Medium | Manual copy/paste with tracking |

## Documentation

| Document | Description |
|----------|-------------|
| [License](docs/LICENSE.md) | Source-available license terms |
| [Roadmap](docs/ROADMAP.md) | Planned features |

## License

Source-available. Free to use and modify. See [docs/LICENSE.md](docs/LICENSE.md).
