# vihi-interaction-service

Interactions service for the Vihi platform. Handles all user interactions with videos including:

- **Explicit Interactions**: Likes, comments, shares, bookmarks, reports
- **Implicit Behavioral Tracking**: Watch time, replays, skips, scrolling patterns
- **Analytics**: Engagement stats, user profiles for ML recommendations

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     vihi-interaction-service                       │
├─────────────────────────────────────────────────────────────┤
│  Handler Layer (Connect-RPC)                                │
│    └─ Validates requests, converts proto <-> domain        │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                              │
│    └─ Business logic, validation, NATS publishing          │
├─────────────────────────────────────────────────────────────┤
│  Repository Layer                                           │
│    └─ Database operations (PostgreSQL)                      │
├─────────────────────────────────────────────────────────────┤
│  External Dependencies                                      │
│    ├─ PostgreSQL (persistent storage)                       │
│    ├─ Redis (caching, view deduplication)                   │
│    └─ NATS (event streaming for ML pipeline)                │
└─────────────────────────────────────────────────────────────┘
```

## Features

### Explicit Interactions

| Feature | Description |
|---------|-------------|
| **Likes** | Like/unlike videos with toggle behavior |
| **Comments** | Create, edit, delete comments with nested replies |
| **Shares** | Track shares with platform breakdown |
| **Bookmarks** | Save videos with optional collections |
| **Reports** | Report content violations |

### Implicit Tracking

| Signal | Description | ML Weight |
|--------|-------------|-----------|
| Watch time % | Primary engagement metric | Critical |
| Replay | Strong interest signal | Very High |
| Skip (<2s) | Content mismatch | Negative |
| Complete (>90%) | Full engagement | High |
| Sound on/off | Audio preference | Medium |

### View Deduplication

Views are deduplicated using a 30-minute session window:
- Same user watching same video within 30 minutes = single view
- After 30 minutes = new view counted

## Getting Started

### Prerequisites

- Go 1.25.1+
- PostgreSQL 18+
- Redis 8+
- NATS

### Setup

1. Copy environment file:
```bash
cp env.example .env
```

2. Create database:
```bash
psql -U vihi -c "CREATE DATABASE vihi_ixns;"
```

3. Run migrations:
```bash
make migrate-up
```

4. Run the service:
```bash
make run
```

### API Endpoints

The service exposes Connect-RPC endpoints at `http://localhost:8003`:

- `POST /ixns.v1.InteractionsService/LikeVideo`
- `POST /ixns.v1.InteractionsService/CreateComment`
- `POST /ixns.v1.InteractionsService/TrackVideoView`
- `POST /ixns.v1.InteractionsService/BatchTrackEvents`
- ... and more

### Health Checks

- `GET /health` - Liveness check
- `GET /ready` - Readiness check (includes DB)

## NATS Subjects

The service publishes events to these subjects for downstream consumers:

| Topic | Description |
|-------|-------------|
| `ixns.likes` | Like/unlike events |
| `ixns.comments` | Comment CRUD events |
| `ixns.shares` | Share events |
| `ixns.views` | View start/complete events |
| `ixns.events` | Raw behavioral events (high volume) |

## Development

```bash
# Run tests
make test

# Run with hot reload
make dev

# Build Docker image
make docker-build
```

## Configuration

See `env.example` for all available configuration options.

## License

Proprietary - Neosenth

