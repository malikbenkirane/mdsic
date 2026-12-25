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

## links (styling/focus-visible path)

```mermaid
graph TD
    Login[Shell writer]
    Server[Server]
    Login --> Server
    click Login href "https://github.com/" "Open GitHub"
    click Server href "https://example.com/" "Open example"
```

## intentionally broken (fail-fence path)

```mermaid
graph TD
    A --> [unclosed-bracket
```
