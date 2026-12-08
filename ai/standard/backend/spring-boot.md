# Spring Boot

- Scope: `**/*.java`, `**/*.kt` in a Spring Boot app; `application*.yml`, `application*.properties`.
- Sources: Spring Boot 4.1.2 (https://endoflife.date/api/spring-boot.json, secondary, fetched 2026-11-03); Java LTS 25 (https://endoflife.date/api/oracle-jdk.json, secondary, fetched 2026-11-03); reference docs https://docs.spring.io/spring-boot/ (not fetched).

## Reject the PR

- **BE-SPRING-01** (spring-validation) Request bodies are records or DTOs with Bean Validation annotations and `@Valid`; entities are never request or response types.
- **BE-SPRING-02** (spring-di) Constructor injection only; no field `@Autowired`.
- **BE-SPRING-03** (spring-transactions) `@Transactional` sits on service methods, not controllers; no remote call inside a database transaction.
- **BE-SPRING-04** (spring-errors) A `@RestControllerAdvice` returns `ProblemDetail`.

## Verify

- `./mvnw verify` or `./gradlew check` passes; slice tests (`@WebMvcTest`, `@DataJpaTest`) and Testcontainers integration tests cover the change.
