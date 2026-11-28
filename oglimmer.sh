#!/usr/bin/env bash
# Build the time-tells image (frontend + backend in one), push it and restart the deployment.
# Same shape as status-tacos/oglimmer.sh, cut down to the build command.

set -euo pipefail

SCRIPT_NAME=$(basename "$0")
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

DEFAULT_REGISTRIES=("ghcr.io/oglimmer")
IMAGE_NAME="time-tells"

REGISTRIES=("${DEFAULT_REGISTRIES[@]}")
DEPLOYMENT="${DEPLOYMENT:-time-tells}"
VERBOSE="${VERBOSE:-false}"
DRY_RUN="${DRY_RUN:-false}"
RESTART="${RESTART:-true}"
PUSH="${PUSH:-true}"
PLATFORM="${PLATFORM:-multi}"
# Restart hook: rolls out in-cluster when kubectl is not available (e.g. CI runners).
RESTART_HOOK_URL="${RESTART_HOOK_URL:-https://restart.oglimmer.com/restart}"
K8S_NAMESPACE="${K8S_NAMESPACE:-default}"
COMMAND=""

if [[ -t 1 ]] && command -v tput >/dev/null 2>&1; then
  BOLD="$(tput bold)" GREEN="$(tput setaf 2)" YELLOW="$(tput setaf 3)"
  RED="$(tput setaf 1)" BLUE="$(tput setaf 4)" RESET="$(tput sgr0)"
else
  BOLD="" GREEN="" YELLOW="" RED="" BLUE="" RESET=""
fi

log_info() { echo -e "${BLUE}[INFO]${RESET} $1"; }
log_success() { echo -e "${GREEN}[SUCCESS]${RESET} $1"; }
log_warning() { echo -e "${YELLOW}[WARNING]${RESET} $1"; }
log_error() { echo -e "${RED}[ERROR]${RESET} $1" >&2; }
log_verbose() { if [[ "$VERBOSE" == true ]]; then echo -e "${BLUE}[VERBOSE]${RESET} $1"; fi; }

# Run a command given as arguments, honoring --dry-run and --verbose.
run() {
    if [[ "$DRY_RUN" == true ]]; then
        echo -e "${YELLOW}[DRY-RUN]${RESET} $*"
        return 0
    fi
    log_verbose "Executing: $*"
    if [[ "$VERBOSE" == true ]]; then
        "$@"
    else
        "$@" >/dev/null 2>&1
    fi
}

show_help() {
    cat << EOF
Usage: ${SCRIPT_NAME} COMMAND [OPTIONS]

Build, push and deploy time-tells (one image: Go backend + Vue frontend).

COMMANDS:
    build               Build the image, push it and restart the deployment
    help                Show this help message

BUILD OPTIONS:
    -v, --verbose               Enable verbose output
    -n, --no-restart            Skip the Kubernetes deployment restart
    --no-push                   Skip pushing the image to the registry
    --dry-run                   Show what would be done without executing
    --registries "REG1,REG2"    Comma-separated registries to push to (default: ${DEFAULT_REGISTRIES[0]})
                                The image is tagged REGISTRY/${IMAGE_NAME}:latest and :<git sha>
    --deploy NAME               Deployment name to restart (default: ${DEPLOYMENT})
    --platform PLATFORM         amd64 | arm64 | multi (both, default) | auto (current platform)
    -h, --help                  Show this help message

EXAMPLES:
    ${SCRIPT_NAME} build                          # Build multi-arch, push, restart
    ${SCRIPT_NAME} build -v                       # Same, with verbose output
    ${SCRIPT_NAME} build --dry-run                # Print the commands only
    ${SCRIPT_NAME} build --platform arm64 --no-push   # Local arm64 image, no push, no restart

ENVIRONMENT VARIABLES:
    DEPLOYMENT              Deployment name to restart (default: time-tells)
    PLATFORM                amd64|arm64|multi|auto
    DEFAULT_REGISTRIES_ENV  Override registries (comma-separated)
    VERBOSE, DRY_RUN, PUSH, RESTART   true/false
    RESTART_TOKEN           Bearer token for the restart hook (used when kubectl is unavailable, e.g. CI)
    RESTART_HOOK_URL        Restart hook base URL (default: https://restart.oglimmer.com/restart)
    K8S_NAMESPACE           Namespace for the restart (default: default)

EOF
}

split_registries() {
    REGISTRIES=()
    local reg
    IFS=',' read -ra parts <<< "$1"
    for reg in "${parts[@]}"; do
        reg="$(echo "$reg" | xargs)"
        [[ -n "$reg" ]] && REGISTRIES+=("$reg")
    done
}

parse_args() {
    case "${1:-}" in
        build) COMMAND=build; shift ;;
        help|-h|--help) COMMAND=help; return ;;
        *) log_error "Unknown command: ${1:-}"; show_help; exit 1 ;;
    esac

    while [[ $# -gt 0 ]]; do
        case $1 in
            -v|--verbose) VERBOSE=true; shift ;;
            -n|--no-restart) RESTART=false; shift ;;
            --no-push) PUSH=false; shift ;;
            --dry-run) DRY_RUN=true; shift ;;
            --registries) split_registries "${2:?--registries needs a value}"; shift 2 ;;
            --deploy) DEPLOYMENT="${2:?--deploy needs a value}"; shift 2 ;;
            --platform) PLATFORM="${2:?--platform needs a value}"; shift 2 ;;
            -h|--help) COMMAND=help; return ;;
            *) log_error "Unknown option: $1"; show_help; exit 1 ;;
        esac
    done

    if [[ -n "${DEFAULT_REGISTRIES_ENV:-}" ]]; then
        split_registries "$DEFAULT_REGISTRIES_ENV"
    fi
    if [[ ${#REGISTRIES[@]} -eq 0 ]]; then
        log_error "No registry given"
        exit 1
    fi
    if [[ ! "$PLATFORM" =~ ^(amd64|arm64|multi|auto)$ ]]; then
        log_error "Invalid platform: $PLATFORM. Must be one of: amd64, arm64, multi, auto"
        exit 1
    fi
    if [[ "$PUSH" == false && "$PLATFORM" == multi ]]; then
        log_error "A multi-platform image cannot be loaded locally. Use --platform amd64|arm64|auto with --no-push."
        exit 1
    fi
    if [[ "$PUSH" == false && "$RESTART" == true ]]; then
        log_warning "Cannot restart the deployment without pushing the image. Setting --no-restart."
        RESTART=false
    fi
}

check_prerequisites() {
    if ! command -v docker >/dev/null 2>&1; then
        log_error "Missing required dependency: docker"
        exit 1
    fi
    if [[ "$RESTART" == true ]] && ! command -v kubectl >/dev/null 2>&1 && [[ -z "${RESTART_TOKEN:-}" ]]; then
        log_error "Restart requested but kubectl is not available and RESTART_TOKEN is not set"
        echo "Install kubectl, set RESTART_TOKEN, or pass --no-restart." >&2
        exit 1
    fi
    if [[ "$DRY_RUN" == true ]]; then
        return
    fi
    if ! docker info >/dev/null 2>&1; then
        log_error "Docker daemon is not reachable (check: docker context show)"
        exit 1
    fi
    if ! docker buildx version >/dev/null 2>&1; then
        log_error "docker buildx is required but not available"
        exit 1
    fi
    if [[ "$PLATFORM" == multi ]] && ! docker buildx inspect >/dev/null 2>&1; then
        log_info "Creating buildx builder instance..."
        docker buildx create --use --name multiplatform-builder --driver docker-container >/dev/null 2>&1 || true
    fi
}

build_image() {
    local git_sha
    git_sha=$(git -C "$SCRIPT_DIR" rev-parse HEAD 2>/dev/null || echo "unknown")

    local args=(docker buildx build)
    case "$PLATFORM" in
        amd64) args+=(--platform linux/amd64) ;;
        arm64) args+=(--platform linux/arm64) ;;
        multi) args+=(--platform "linux/amd64,linux/arm64") ;;
    esac

    local reg
    log_info "Building image for ${#REGISTRIES[@]} registry(ies):"
    for reg in "${REGISTRIES[@]}"; do
        log_info "  - $reg/$IMAGE_NAME:latest"
        args+=(--tag "$reg/$IMAGE_NAME:latest")
        if [[ "$git_sha" != unknown ]]; then
            args+=(--tag "$reg/$IMAGE_NAME:$git_sha")
        fi
    done

    # Same labels as CI: image.source links the ghcr package to the repo.
    args+=(
        --label "org.opencontainers.image.source=https://github.com/oglimmer/time-tells"
        --label "org.opencontainers.image.revision=$git_sha"
        --label "org.opencontainers.image.title=$IMAGE_NAME"
    )

    if [[ "$PUSH" == true ]]; then
        args+=(--push)
    else
        args+=(--load)
    fi
    args+=("$SCRIPT_DIR")

    if run "${args[@]}"; then
        if [[ "$PUSH" == true ]]; then
            log_success "Image built and pushed"
        else
            log_success "Image built and loaded locally (not pushed)"
        fi
    else
        log_error "Failed to build the image (run with -v to see the output)"
        exit 1
    fi
}

# The token is never echoed, even in dry-run/verbose mode.
restart_via_hook() {
    local url="${RESTART_HOOK_URL}/${K8S_NAMESPACE}/${DEPLOYMENT}"
    log_info "Restarting $DEPLOYMENT via hook: $url"
    if [[ "$DRY_RUN" == true ]]; then
        echo -e "${YELLOW}[DRY-RUN]${RESET} curl -fsS -X POST -H 'Authorization: Bearer ***' $url"
        return 0
    fi
    if ! curl -fsS -X POST -H "Authorization: Bearer ${RESTART_TOKEN}" "$url" >/dev/null; then
        log_error "Failed to trigger restart for $DEPLOYMENT via hook"
        exit 1
    fi
    log_success "Deployment $DEPLOYMENT restart triggered via hook"
}

restart_deployment() {
    if ! command -v kubectl >/dev/null 2>&1; then
        restart_via_hook
        return
    fi
    log_info "Restarting deployment: $DEPLOYMENT (context: $(kubectl config current-context 2>/dev/null || echo unknown))"
    if run kubectl -n "$K8S_NAMESPACE" rollout restart "deployment/$DEPLOYMENT"; then
        log_success "Deployment $DEPLOYMENT restarted"
        if [[ "$VERBOSE" == true && "$DRY_RUN" != true ]]; then
            log_info "Waiting for rollout to complete..."
            kubectl -n "$K8S_NAMESPACE" rollout status "deployment/$DEPLOYMENT" --timeout=300s
        fi
    else
        log_error "Failed to restart deployment: $DEPLOYMENT"
        exit 1
    fi
}

execute_build() {
    echo -e "${BOLD}=== Build Configuration ===${RESET}"
    echo "Registries:        ${REGISTRIES[*]}"
    echo "Image:             $IMAGE_NAME"
    echo "Platform:          $PLATFORM"
    echo "Push to Registry:  $PUSH"
    echo "Restart K8s:       $RESTART"
    echo "Deployment:        $K8S_NAMESPACE/$DEPLOYMENT"
    echo "Dry-run:           $DRY_RUN"
    echo "Verbose:           $VERBOSE"
    echo -e "${BOLD}===========================${RESET}"
    echo

    build_image

    if [[ "$RESTART" == true ]]; then
        restart_deployment
    else
        log_info "Skipping deployment restart"
    fi

    echo
    echo -e "${BOLD}${GREEN}✓ All operations completed successfully${RESET}"
}

main() {
    if [[ $# -eq 0 ]]; then
        show_help
        exit 0
    fi

    parse_args "$@"

    if [[ "$COMMAND" == help ]]; then
        show_help
        exit 0
    fi

    check_prerequisites
    execute_build
}

main "$@"
