// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package node

import (
	"context"

	"github.com/go-logr/logr"
	liblog "kubegems.io/library/log"
)

type Options struct {
	NodeName string `json:"nodeName,omitempty"`
}

func NewDefaultOptions() *Options {
	return &Options{
		NodeName: "",
	}
}

func Run(ctx context.Context, options *Options) error {
	ctx = logr.NewContext(ctx, liblog.Logger)
	if err := RunNodeAnnotator(ctx, options.NodeName); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}
