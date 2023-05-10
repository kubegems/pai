# NOTICE: IF THE BUILD STAGE IS SLOWLY, DON'T USE ALPINE BASE IMAGE.
# ALPINE IMAGE CAN'T USE WHEELS DIRECTLY, WILL REBUILD DEPENDENCIES.

FROM python:3.10-slim-buster
LABEL maintainer="support@kubegems.io"
COPY ./apt.source.list /etc/apt/source.list
RUN apt update && apt install -y g++ curl git

COPY src /root/workspace
WORKDIR /root/workspace
RUN pip install --upgrade cmake pip -i https://mirrors.cloud.tencent.com/pypi/simple
RUN pip install -r req.txt -i https://mirrors.cloud.tencent.com/pypi/simple
