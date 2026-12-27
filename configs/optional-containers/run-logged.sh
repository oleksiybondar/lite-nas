#!/usr/bin/env bash
set -euo pipefail

# Keep the attached Docker client as the service process and mirror its
# output to the host journal and the file consumed by LiteNAS Log Analysis.
log="/var/log/lite-nas/$1.log"
shift
exec "$@" > >(tee -a -- "$log") 2>&1
