// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package clickhouseexporter

import (
	"strconv"
	"testing"

	"go.opentelemetry.io/collector/pdata/pprofile"
)

var benchmarkStackHash uint64

func BenchmarkProfilesResolveStacks(b *testing.B) {
	const (
		sampleCount = 4096
		stackDepth  = 24
	)
	for _, tc := range []struct {
		name        string
		uniqueCount int
	}{
		{name: "64_unique_stacks", uniqueCount: 64},
		{name: "256_unique_stacks", uniqueCount: 256},
		{name: "1024_unique_stacks", uniqueCount: 1024},
		{name: "4096_unique_stacks", uniqueCount: sampleCount},
	} {
		b.Run(tc.name, func(b *testing.B) {
			profiles := pprofile.NewProfiles()
			dic := profiles.Dictionary()
			dic.StringTable().Append("", "profile.go", "app")
			dic.FunctionTable().AppendEmpty()
			dic.LocationTable().AppendEmpty()
			dic.MappingTable().AppendEmpty()
			dic.MappingTable().AppendEmpty().SetFilenameStrindex(2)
			dic.StackTable().AppendEmpty()

			// Every stack has a distinct leaf and shares the same callers.
			for i := range stackDepth - 1 + tc.uniqueCount {
				nameIndex := int32(dic.StringTable().Len())
				dic.StringTable().Append("function" + strconv.Itoa(i))
				functionIndex := int32(dic.FunctionTable().Len())
				function := dic.FunctionTable().AppendEmpty()
				function.SetNameStrindex(nameIndex)
				function.SetFilenameStrindex(1)
				location := dic.LocationTable().AppendEmpty()
				location.SetAddress(uint64(i+1) * 256)
				location.SetMappingIndex(1)
				line := location.Lines().AppendEmpty()
				line.SetFunctionIndex(functionIndex)
				line.SetLine(int64(i + 1))
			}
			for i := range tc.uniqueCount {
				indices := dic.StackTable().AppendEmpty().LocationIndices()
				indices.Append(int32(stackDepth + i))
				for caller := 1; caller < stackDepth; caller++ {
					indices.Append(int32(caller))
				}
			}

			resource := profiles.ResourceProfiles().AppendEmpty()
			scope := resource.ScopeProfiles().AppendEmpty()
			samples := scope.Profiles().AppendEmpty().Samples()
			samples.EnsureCapacity(sampleCount)
			for i := range sampleCount {
				samples.AppendEmpty().SetStackIndex(int32(i%tc.uniqueCount + 1))
			}

			b.Run("uncached", func(b *testing.B) {
				var hash uint64
				b.ReportAllocs()
				for b.Loop() {
					for _, sample := range samples.All() {
						hash += resolveStack(dic, sample.StackIndex()).hash
					}
				}
				benchmarkStackHash = hash
			})
			b.Run("cached", func(b *testing.B) {
				var hash uint64
				b.ReportAllocs()
				for b.Loop() {
					stacks := make(profileStackCache)
					for _, sample := range samples.All() {
						hash += stacks.resolve(dic, sample.StackIndex()).hash
					}
				}
				benchmarkStackHash = hash
			})
		})
	}
}
