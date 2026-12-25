# Issue 39 acceptance fixtures

Rendered targets for the manual side-by-side checklist in
`docs/issues/39.md` (referenced by the handoff: `docs/issues/assets/39_HANDOFF.md`
and the issue #33 page `39_issue.html`).

## flowchart

```mermaid
graph TD
    Login --> Dashboard
    Dashboard --> Overtime
```

## state diagram (idleBox padding)

```mermaid
stateDiagram-v2
    state idleBox {
        Idle --> Running : start
        Running --> Idle : stop
    }
```

## note (sequence)

```mermaid
sequenceDiagram
    participant U as User
    participant S as Server
    U->>S: request
    Note right of S: compute
    S-->>U: reply
```

## intentionally broken (fail-fence path)

```mermaid
graph TD
    A --> [unclosed-bracket
```
