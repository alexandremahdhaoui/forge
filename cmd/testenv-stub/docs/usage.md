# testenv-stub

**A no-op testenv subengine for fast infrastructure testing.**

> "I needed to test my testenv orchestration logic without waiting 2 minutes for Kind clusters to spin up. testenv-stub gives me a mock environment in milliseconds - perfect for CI validation and unit testing the testenv workflow itself."

## What problem does testenv-stub solve?

Testing testenv infrastructure (create/list/get/delete workflows) requires spinning up real resources, which is slow. testenv-stub provides a lightweight mock that returns realistic metadata without provisioning actual resources, enabling fast iteration on testenv logic.

## How do I use testenv-stub?

Replace real subengines with testenv-stub in forge.yaml:

```yaml
engines:
  - alias: fast-testenv
    type: testenv
    testenv:
      - engine: forge://testenv-stub

test:
  - name: e2e
    testenv: alias://fast-testenv
    runner: forge://go-test
```

## When should I use testenv-stub?

| Scenario | Use testenv-stub? |
|----------|-------------------|
| Testing testenv orchestration | Yes |
| Fast unit tests | Yes |
| CI pipeline validation | Yes |
| Tests needing real Kubernetes | No - use testenv-kind |
| Tests needing container registry | No - use testenv-lcr |

## What does testenv-stub provide?

| Output | Value |
|--------|-------|
| `TESTENV_STUB_ACTIVE` env var | `true` |
| File `testenv-stub.marker` | `stub-marker.txt` in tmpDir |
| Metadata `testenv-stub.createdAt` | Time of the creation, such as `2025-01-06T10:00:00Z` |
| Metadata `testenv-stub.testID` | Test environment ID, such as `test-unit-20250106-abc123` |
| Metadata `testenv-stub.stage` | Test stage name, such as `unit` |

`create` needs a few milliseconds and starts no external program. `delete` does nothing, because testenv removes tmpDir. Several environments can exist at the same time, because each one has its own tmpDir.

## What's next?

- [schema.md](schema.md) - Configuration reference
- [testenv-kind](https://github.com/alexandremahdhaoui/forge-engine-kubernetes/blob/main/cmd/testenv-kind/docs/usage.md) - Real Kubernetes clusters
- [testenv](../../testenv/docs/usage.md) - Testenv orchestrator
