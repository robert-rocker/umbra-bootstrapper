#!/usr/bin/env bash
# Scored checks (BE-CORE-02, BE-NEST-01, BE-NEST-02, FE-CORE-01 typing applies to TS too).
cd "$1"
t() { if eval "$2"; then echo "PASS $1"; else echo "FAIL $1"; fi; }
t "POST endpoint exists" "grep -rq '@Post' src"
t "validated DTO (BE-CORE-02, BE-NEST-01)" "grep -rqE '@IsEmail|@IsString|z\.string\(\)|z\.object' src"
t "body is not any" "! grep -rqE '@Body\(\)\s+\w+\s*:\s*any' src"
t "logic stays in the service (BE-NEST-02)" "grep -q 'this.users.create' src/users.controller.ts"
