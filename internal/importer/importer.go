// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package importer reads a bank file into the provider neutral types. One
// subpackage per format does the parsing. This package picks the format.
package importer

import (
	"bytes"
	"fmt"
	"io"

	"github.com/ostendorf-cloud/fintrack/internal/importer/camt053"
	"github.com/ostendorf-cloud/fintrack/internal/importer/csv"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

// MaxSize is the largest file Parse accepts. It matches the import limit of
// docs/api.md.
const MaxSize = 10 << 20

// Format names an import format.
type Format string

// The supported formats.
const (
	CSV     Format = "csv"
	CAMT053 Format = "camt053"
)

// Detect names the format of a file from its first bytes. A file that starts
// with an XML tag is CAMT.053, anything else is CSV.
func Detect(data []byte) Format {
	head := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if bytes.HasPrefix(head, []byte("<")) {
		return CAMT053
	}

	return CSV
}

// Parse reads a file in the given format. An empty format is detected.
func Parse(r io.Reader, format Format) (provider.Statement, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return provider.Statement{}, fmt.Errorf("read import file: %w", err)
	}

	if len(data) > MaxSize {
		return provider.Statement{}, fmt.Errorf("%w: the file is larger than %d bytes", provider.ErrInvalidFile, MaxSize)
	}

	if format == "" {
		format = Detect(data)
	}

	var st provider.Statement

	switch format {
	case CSV:
		st, err = csv.Parse(bytes.NewReader(data))
	case CAMT053:
		st, err = camt053.Parse(bytes.NewReader(data))
	default:
		return provider.Statement{}, fmt.Errorf("%w: unknown format %q", provider.ErrInvalidFile, format)
	}

	if err != nil {
		return provider.Statement{}, err
	}

	if err := validate(st); err != nil {
		return provider.Statement{}, err
	}

	return st, nil
}
