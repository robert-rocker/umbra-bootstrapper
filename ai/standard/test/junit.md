# JUnit

- Scope: `**/*Test.java`, `**/*IT.java`, `**/*Test.kt`.
- Sources: JUnit Jupiter 6.1.3 (https://repo1.maven.org/maven2/org/junit/jupiter/junit-jupiter/maven-metadata.xml, fetched 2026-11-03); reference docs https://docs.junit.org (not fetched).

## Reject the PR

- **TEST-JUNIT-01** (junit-assertions) One behavior per test, named for it (`@DisplayName` or a sentence-style method name); assertions with AssertJ or JUnit `assertAll` for grouped checks.
- **TEST-JUNIT-02** (junit-integration) Integration tests (`*IT`) run against Testcontainers, not in-memory substitutes of the real database.

## Verify

- `./mvnw verify` (Surefire and Failsafe) or `./gradlew check` passes.
