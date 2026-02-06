# Tests

This directory contains test files for the vihi-ixns-service.

## Directory Structure

```
tests/
├── integration/    # Integration tests with real database
├── e2e/           # End-to-end workflow tests
├── fixtures/      # Test data and fixtures
├── TEST_PLAN.md   # Comprehensive test plan and scenarios
└── TEST_COVERAGE_CHECKLIST.md  # Test coverage tracking checklist
```

## Running Tests

### Integration Tests

Integration tests require a running PostgreSQL database. Set the `TEST_DATABASE_URL` environment variable:

```bash
export TEST_DATABASE_URL="postgres://vihi:vihi123@localhost:5432/vihi_db_test?sslmode=disable"
```

Run integration tests:

```bash
go test -v ./tests/integration/...
```

### End-to-End Tests

E2E tests require the full service stack (PostgreSQL, Redis, Kafka):

```bash
go test -v ./tests/e2e/...
```

## Test Approach

Since the service uses concrete repository types (not interfaces), the tests focus on:

1. **Integration Testing**: Testing with real database to verify business logic and database constraints
2. **Edge Case Testing**: Testing boundary conditions, concurrent requests, and error scenarios
3. **Database Verification**: Directly querying the database to verify data integrity

## Test Coverage Goals

- Overall Line Coverage: > 80%
- Edge Cases Covered: > 90%
- Database Constraints Tested: 100%
- API Endpoints Tested: 100%
