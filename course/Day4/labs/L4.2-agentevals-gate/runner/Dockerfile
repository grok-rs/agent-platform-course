# The official Actions runner plus the agentevals CLI, so a job needs no package downloads.
FROM ghcr.io/actions/actions-runner:2.339.0@sha256:10b27a808cadac719f97ba54e0aad3f97de2809fae33a9d7c0e7173147952359
USER root
RUN apt-get update && apt-get install -y --no-install-recommends python3-venv && rm -rf /var/lib/apt/lists/* \
 && python3 -m venv /opt/evals && /opt/evals/bin/pip install --no-cache-dir agentevals-cli==0.13.0 \
 && ln -s /opt/evals/bin/agentevals /usr/local/bin/agentevals
USER runner
