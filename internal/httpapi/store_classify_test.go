// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi_test

import "github.com/ostendorf-cloud/fintrack/internal/storage"

func (f *fakeStore) Categories() storage.CategoryRepository           { return nil }
func (f *fakeStore) Tags() storage.TagRepository                      { return nil }
func (f *fakeStore) Projects() storage.ProjectRepository              { return nil }
func (f *fakeStore) Rules() storage.RuleRepository                    { return nil }
func (f *fakeStore) Classification() storage.ClassificationRepository { return nil }
func (f *fakeStore) Stats() storage.StatsRepository                   { return nil }
