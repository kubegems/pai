#!/bin/bash
# Copyright (C) 2023 The Kubegems Authors
#
# This program is free software: you can redistribute it and/or modify
# it under the terms of the GNU Affero General Public License as published
# by the Free Software Foundation, either version 3 of the License, or
# (at your option) any later version.
#
# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
# GNU Affero General Public License for more details.
#
# You should have received a copy of the GNU Affero General Public License
# along with this program.  If not, see <https://www.gnu.org/licenses/>.


cat > tmp/volcano/master.host << EOF
master.local
EOF

cat > tmp/volcano/worker.host << EOF
worker.localhost
EOF

HOSTFILE_PATH=./tmp/hostfile  \
TARGET_CIDR=0.0.0.0/0 \
VOLCANO_DIR=./tmp/volcano \
MASTER_ROLE=master \
go run main.go