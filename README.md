# Java Buildpack Memory Calculator (JDK 21 / JDK 25 & Spring Boot Guide)

컨테이너 환경(Docker / Kubernetes)에서 **JDK 21 및 JDK 25 LTS** 기반 **Spring Boot** 애플리케이션의 OOMKilled(Exit Code 137)를 방지하고, 컨테이너 메모리 한도 내에서 최적의 JVM 메모리 옵션을 자동 계산해 주는 CLI 도구입니다.

기존 Cloud Foundry Java Buildpack Memory Calculator v3의 레거시(Java 7 PermGen, Go 1.5 Godep, 고정 10M Direct Memory, 0% Headroom 등)를 제거하고 현대적인 Spring Boot 및 JDK 21/25 환경에 맞게 전면 재설계되었습니다.

---

## 목차

1. [기존 v3 대비 주요 개선 사항](#1-기존-v3-대비-주요-개선-사항)
2. [메모리 계산 원리](#2-메모리-계산-원리)
3. [JDK 21 vs JDK 25 지원 기능](#3-jdk-21-vs-jdk-25-지원-기능)
4. [Spring Boot 워크로드 프로파일 가이드](#4-spring-boot-워크로드-프로파일-가이드)
5. [실전 적용 가이드 (CLI / Docker / Kubernetes)](#5-실전-적용-가이드-cli--docker--kubernetes)
6. [CLI 플래그 레퍼런스](#6-cli-플래그-레퍼런스)
7. [빌드 및 테스트](#7-빌드-및-테스트)

---

## 1. 기존 v3 대비 주요 개선 사항

| 항목 | 기존 v3 (2015–2018) | 개선 버전 (JDK 21 / 25 & Spring Boot) |
| :--- | :--- | :--- |
| **대상 JVM** | Java 7 (PermGen) / Java 8 | **JDK 21 & JDK 25 LTS** (PermGen 완전 제거) |
| **Headroom 기본값** | `0%` (컨테이너 OOM 위험 높음) | GC별 자동 적용 (`G1: 12%`, `ZGC: 15%`, `Serial: 8%`, `Parallel: 10%`) |
| **Direct Memory** | `10M` 고정 (WebFlux/Netty OOM 빈발) | 프로파일·컨테이너 크기별 적응형 (`16M` ~ `256M`) |
| **Code Cache** | `240M` 고정 (소형 컨테이너 힙 고갈) | 컨테이너 크기별 적응형 (`64M` / `128M` / `240M`) |
| **Virtual Threads** | 미지원 | `virtual-threads` 프로파일 (플랫폼 스레드만 `-Xss` 계산, JDK 25 JEP 491 반영) |
| **메모리 한도 입력** | `-totMemory` 필수 | 생략 시 **cgroup v2 / v1 / `/proc/meminfo` 자동 감지**, K8s 단위(`Mi`, `Gi`) 지원 |
| **클래스 수 추정** | `-loadedClasses` 수동 필수 | `-app-path`로 **Spring Boot Fat JAR/디렉토리 자동 스캔** 또는 프로파일 기본값 |
| **GC / 힙 확장 옵션** | 미지원 | `-gc`, `-xms-ratio`, `-compact-headers`(JDK 25), `-explain` 상세 리포트 |
| **빌드 시스템** | Go 1.5 `Godeps` | 표준 라이브러리 전용 **Go Modules** (외부 의존성 0개) |

---

## 2. 메모리 계산 원리

컨테이너에 할당된 전체 메모리(`TotalMemory`)에서 JVM/GC/OS 네이티브 오버헤드(`Headroom`)와 비힙(Non-Heap) 영역을 제외한 나머지를 Java Heap(`-Xmx`)으로 배분합니다.

```text
AvailableMemory = TotalMemory × (100 - Headroom%) / 100
NonHeap         = MaxMetaspaceSize + ReservedCodeCacheSize + MaxDirectMemorySize + (StackSize × PlatformThreads)
MaxHeap (-Xmx)  = AvailableMemory - NonHeap
```

* **Metaspace (`-XX:MaxMetaspaceSize`)**: `5,800 bytes × LoadedClasses + 14,000,000 bytes`
  * `-vm-options`에 `-XX:AOTCache=` 또는 `-XX:SharedArchiveFile=`가 감지되면 공유 메타데이터를 반영해 **10% 절감** 적용.
* **Code Cache (`-XX:ReservedCodeCacheSize`)**:
  * `< 512 MiB` → `64M` / `< 1 GiB` → `128M` / `>= 1 GiB` → `240M`
* **Thread Stacks (`-Xss × PlatformThreads`)**: 기본 `-Xss1M` (사용자 `-vm-options`로 `-Xss512K` 등 재정의 가능).
* **사용자 옵션 우선 원칙**: `-vm-options`에 사용자가 직접 지정한 메모리 옵션(명시적 `0` 포함), GC 플래그, `-XX:MaxRAMPercentage=`는 그대로 존중하며 계산 결과(`stdout`)에서 중복 출력하지 않습니다.

---

## 3. JDK 21 vs JDK 25 지원 기능

`-jdk=21`(기본값) 또는 `-jdk=25` 플래그에 따라 버전별 HotSpot 변경 사항을 자동 반영합니다.

| 기능 | JDK 21 (`-jdk=21`) | JDK 25 (`-jdk=25`) |
| :--- | :--- | :--- |
| **Generational ZGC (`-gc=zgc`)** | `-XX:+UseZGC -XX:+ZGenerational` (JEP 439) | `-XX:+UseZGC` (JEP 490에서 비세대 ZGC 제거 반영) |
| **Compact Object Headers (`-compact-headers`)** | 미지원 (지정 시 오류 반환) | `-XX:+UseCompactObjectHeaders` (JEP 519 정식 기능) |
| **Virtual Threads 플랫폼 스레드 기본값** | `60` | `50` (JEP 491 `synchronized` 핀닝 해소 반영) |
| **AOT Cache / AppCDS 감지** | `-XX:SharedArchiveFile=` 감지 | `-XX:AOTCache=` (JEP 483/514) 및 `-XX:SharedArchiveFile=` 감지 |

---

## 4. Spring Boot 워크로드 프로파일 가이드

`-profile` 플래그로 Spring Boot 애플리케이션 유형에 맞는 현실적인 기본값을 즉시 적용할 수 있습니다.

| 프로파일 (`-profile`) | 권장 대상 | 기본 플랫폼 스레드 | 기본 Direct Memory | 기본 클래스 수 |
| :--- | :--- | :--- | :--- | :--- |
| **`mvc`** *(기본값)* | Spring Boot Web MVC (Tomcat) | `<=512M`: 100 / `<=2G`: 200 / `>2G`: 250 | `<2G`: 32M / `>=2G`: 64M | 16,000 |
| **`virtual-threads`** | Spring Boot 3.2+ (`spring.threads.virtual.enabled=true`) | JDK 21: 60 / JDK 25: 50 | `<2G`: 32M / `>=2G`: 64M | 16,000 |
| **`webflux`** | Spring WebFlux (Reactor Netty), gRPC, R2DBC | 80 | `<1G`: 64M / `<4G`: 128M / `>=4G`: 256M | 15,000 |
| **`batch`** | Spring Batch, CLI, 비동기 워커 | 50 | 16M | 12,000 |

### 자동 GC 선택 (`-gc=auto`, 기본값)
1. `-vm-options`에 사용자가 GC 플래그를 이미 지정했다면 해당 GC를 유지합니다.
2. 컨테이너 메모리가 `512 MiB` 이하이면 **`serial`**(`-XX:+UseSerialGC`, Headroom 8%)을 선택합니다.
3. `batch` 프로파일이면 **`parallel`**(`-XX:+UseParallelGC`, Headroom 10%)을 선택합니다.
4. 그 외 일반 웹 애플리케이션은 **`g1`**(`-XX:+UseG1GC`, Headroom 12%)을 선택합니다.

---

## 5. 실전 적용 가이드 (CLI / Docker / Kubernetes)

### 5.1 기본 CLI 실행 예시

**1) Spring Boot 3.2+ Virtual Threads (2Gi 컨테이너, `-Xms == -Xmx` 고정 + 리포트 출력)**
```bash
java-buildpack-memory-calculator \
  -total-memory=2Gi \
  -profile=virtual-threads \
  -xms-ratio=1.0 \
  -explain
```
* `stdout`에는 JVM 플래그만 출력되고, `-explain` 상세 리포트는 `stderr`로 출력되므로 쉘 치환(`$(...)`) 시 충돌하지 않습니다.

**2) JDK 25 + Spring WebFlux + Generational ZGC + Compact Object Headers + Fat JAR 스캔**
```bash
java-buildpack-memory-calculator \
  -jdk=25 \
  -total-memory=4Gi \
  -profile=webflux \
  -gc=zgc \
  -compact-headers \
  -app-path=build/libs/my-app.jar \
  -explain
```

**3) 기존 `JAVA_OPTS`와 병행 사용 (일부 옵션 수동 지정)**
```bash
java-buildpack-memory-calculator \
  -total-memory=2Gi \
  -profile=mvc \
  -vm-options="-Xss512K -XX:MaxDirectMemorySize=128M"
```

### 5.2 Docker 멀티스테이지 빌드 및 엔트리포인트 예시

```dockerfile
# 1. Calculator 빌드
FROM golang:1.24-alpine AS calc-builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/java-buildpack-memory-calculator .

# 2. Spring Boot 런타임 (JDK 21 또는 JDK 25)
FROM eclipse-temurin:21-jre-alpine
WORKDIR /app
COPY --from=calc-builder /out/java-buildpack-memory-calculator /usr/local/bin/
COPY build/libs/app.jar /app/app.jar

# 컨테이너 cgroup 메모리 한도를 자동 감지하여 JAVA_OPTS 구성
ENTRYPOINT ["/bin/sh", "-c", "\
  CALC_OPTS=$(java-buildpack-memory-calculator \
    -jdk=21 \
    -profile=virtual-threads \
    -app-path=/app/app.jar \
    -xms-ratio=1.0 \
    -vm-options=\"${JAVA_OPTS}\" \
    -explain) && \
  exec java ${CALC_OPTS} ${JAVA_OPTS} -jar /app/app.jar \
"]
```

### 5.3 Kubernetes Deployment 예시

Kubernetes Pod에 `resources.limits.memory`가 설정되어 있으면 `-total-memory` 없이 cgroup v2(`/sys/fs/cgroup/memory.max`) 또는 cgroup v1을 자동 감지합니다.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: spring-boot-api
spec:
  template:
    spec:
      containers:
        - name: app
          image: my-registry/spring-boot-api:latest
          resources:
            requests:
              memory: "2Gi"
              cpu: "1000m"
            limits:
              memory: "2Gi"
          env:
            - name: JAVA_OPTS
              value: "-XX:+ExitOnOutOfMemoryError -Dfile.encoding=UTF-8"
```

---

## 6. CLI 플래그 레퍼런스

| 플래그 | 기본값 | 설명 |
| :--- | :--- | :--- |
| `-total-memory` | *(자동 감지)* | 전체 가용 메모리 (`512M`, `2Gi`, `1G` 등). 생략 시 cgroup v2 → v1 → `/proc/meminfo` 순으로 감지 |
| `-jdk` | `21` | 대상 JDK LTS 버전 (`21` 또는 `25`) |
| `-profile` | `mvc` | Spring Boot 프로파일 (`mvc`, `virtual-threads`, `webflux`, `batch`) |
| `-gc` | `auto` | GC 전략 (`auto`, `g1`, `zgc`, `serial`, `parallel`) |
| `-emit-gc` | `true` | `-vm-options`에 GC 지정이 없을 때 선택된 GC 플래그 출력 여부 |
| `-threads` | `0` *(프로파일 기본값)* | 플랫폼 스레드 수 |
| `-loaded-classes` | `0` *(자동)* | 로드될 클래스 수 추정치 (`-app-path` 미지정 시 프로파일 기본값 사용) |
| `-app-path` | `""` | Spring Boot Fat JAR/WAR, 일반 JAR 또는 압축 해제 디렉토리 경로 |
| `-class-load-factor` | `0.35` | `-app-path` 스캔 시 실제 로드 비율 (`0.0 < factor <= 1.0`, JDK 기본 4,500 클래스 가산) |
| `-headroom` | `-1` *(GC 기본값)* | JVM/GC/OS 네이티브 오버헤드 예약 비율 (`0` ~ `<100`) |
| `-xms-ratio` | `0` *(미출력)* | `-Xmx` 대비 `-Xms` 비율 (`1.0` 지정 시 `-Xms == -Xmx`) |
| `-compact-headers` | `false` | `-XX:+UseCompactObjectHeaders` 활성화 (**JDK 25 전용**, JEP 519) |
| `-vm-options` | `""` | 사용자 지정 JVM 옵션 (`JAVA_OPTS` 등) |
| `-explain` | `false` | 메모리 영역별 배분 상세 리포트 및 튜닝 힌트를 `stderr`에 출력 |
| `-help` | `false` | 도움말 및 사용 예시 출력 |

전체 도움말 출력 원문은 [docs/help.md](docs/help.md)에서도 확인할 수 있습니다.

---

## 7. 빌드 및 테스트

Go 1.24 이상 환경에서 외부 패키지 다운로드 없이 바로 빌드 및 테스트할 수 있습니다.

```bash
# 전체 단위/통합 테스트 실행 (race detector 포함)
./ci/test.sh

# 현재 OS/아키텍처용 바이너리 빌드
go build -o java-buildpack-memory-calculator .

# 멀티 플랫폼 크로스 컴파일 (linux/darwin, amd64/arm64 -> dist/)
./ci/build.sh

# docs/help.md 갱신
./docs/generate-docs-from-help.sh
```

---

## License

Apache License 2.0 ([LICENSE](LICENSE))