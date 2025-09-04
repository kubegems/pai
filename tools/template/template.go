// Copyright 2025 The Kubegems Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"text/template"

	"github.com/Masterminds/sprig/v3"
	"sigs.k8s.io/yaml"
)

var (
	f = flag.String("template", "/input/template", "The go template to use.")
	d = flag.String("data", "/input/data", "The YAML file to read configuration from.")
	o = flag.String("output", "", "This is the file that the output will be written to. If not set, will print to stdout")
)

func main() {
	flag.Parse()

	var out *os.File
	var err error
	if *o == "" {
		out = os.Stdout
	} else {
		out, err = os.Create(*o)
		if err != nil {
			log.Println(err)
			os.Exit(1)
		}
	}

	d, err := os.ReadFile(*d)
	if err != nil {
		log.Println(err)
		os.Exit(1)
	}

	err = ExecuteTemplate(d, out, *f)
	if err != nil {
		log.Println(err)
		os.Exit(1)
	}
}

// ExecuteTemplate
func ExecuteTemplate(b []byte, o io.Writer, t string) error {
	tpl, err := template.New(filepath.Base(t)).Funcs(sprig.TxtFuncMap()).ParseFiles(t)
	if err != nil {
		return fmt.Errorf("Error parsing template(s): %v", err)
	}

	var values map[string]any
	err = yaml.Unmarshal(b, &values)
	if err != nil {
		return fmt.Errorf("Failed to parse standard input: %v", err)
	}

	err = tpl.Execute(o, values)
	if err != nil {
		return fmt.Errorf("Failed to parse standard input: %v", err)
	}
	return nil
}
