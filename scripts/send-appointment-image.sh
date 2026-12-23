#!/bin/sh
set -eu

image_path=${1:?"usage: scripts/send-appointment-image.sh IMAGE [webp|avif]"}
format=${2:-webp}

curl --fail-with-body --request POST \
  --form "image=@${image_path}" \
  --form "patient_reference=chart-7" \
  --form "format=${format}" \
  http://localhost:8080/appointments/appt-42/images
