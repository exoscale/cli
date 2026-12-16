package sks

import (
	"testing"

	v3 "github.com/exoscale/egoscale/v3"

	"github.com/stretchr/testify/require"
)

func TestParseSKSNodepoolTaint(t *testing.T) {
	testTaints := []struct {
		input         string
		expectedKey   string
		expectedTaint v3.SKSNodepoolTaint
		err           error
	}{
		{
			input:         "key=value:effect",
			expectedKey:   "key",
			expectedTaint: v3.SKSNodepoolTaint{Value: "value", Effect: "effect"},
			err:           nil,
		},
		{
			input:         "exoscale.com/key=value:effect",
			expectedKey:   "exoscale.com/key",
			expectedTaint: v3.SKSNodepoolTaint{Value: "value", Effect: "effect"},
			err:           nil,
		},
		{
			input: "key=:effect",

			err: errExpectedFormatNodepoolTaint,
		},
		{
			input: "key:effect",
			err:   errExpectedFormatNodepoolTaint,
		},
		{
			input: "key=value",
			err:   errExpectedFormatNodepoolTaint,
		},
		{
			input: "=effect",
			err:   errExpectedFormatNodepoolTaint,
		},
		{
			input: "=:effect",
			err:   errExpectedFormatNodepoolTaint,
		},
		{
			input: "=",
			err:   errExpectedFormatNodepoolTaint,
		},
		{
			input: ":",
			err:   errExpectedFormatNodepoolTaint,
		},
		{
			input: "",
			err:   errExpectedFormatNodepoolTaint,
		},
	}

	for _, test := range testTaints {
		k, v, err := parseSKSNodepoolTaint(test.input)
		require.Equal(t, test.err, err)
		if err != nil {
			continue
		}
		require.Equal(t, test.expectedKey, k)
		require.Equal(t, test.expectedTaint, *v)
	}
}

func TestBuildNvidiaMigProfiles(t *testing.T) {
	tests := []struct {
		name      string
		family    v3.InstanceTypeFamily
		profile   string
		expected  *v3.NvidiaMigProfiles
		expectErr bool
	}{
		{
			name:     "empty returns nil regardless of family",
			family:   v3.InstanceTypeFamilyGpua30,
			profile:  "",
			expected: nil,
		},
		{
			name:     "a30 family profile",
			family:   v3.InstanceTypeFamilyGpua30,
			profile:  "4g.24gb",
			expected: &v3.NvidiaMigProfiles{A3024gb: v3.NvidiaMigProfileA3024gb("4g.24gb")},
		},
		{
			name:     "rtxpro6000 family profile",
			family:   v3.InstanceTypeFamilyGpurtx6000pro,
			profile:  "4g.96gb",
			expected: &v3.NvidiaMigProfiles{Rtxpro600096gb: v3.NvidiaMigProfileRtxpro600096gb("4g.96gb")},
		},
		{
			name:     "rtxpro6000 family profile with suffix",
			family:   v3.InstanceTypeFamilyGpurtx6000pro,
			profile:  "2g.48gb+gfx",
			expected: &v3.NvidiaMigProfiles{Rtxpro600096gb: v3.NvidiaMigProfileRtxpro600096gb("2g.48gb+gfx")},
		},
		{
			name:      "profile not valid for family returns error",
			family:    v3.InstanceTypeFamilyGpua30,
			profile:   "4g.96gb",
			expectErr: true,
		},
		{
			name:      "non-GPU family returns error",
			family:    v3.InstanceTypeFamilyStandard,
			profile:   "4g.24gb",
			expectErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := buildNvidiaMigProfiles(test.family, test.profile)
			if test.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.expected, got)
		})
	}
}

func TestBuildReservedResources(t *testing.T) {
	require.Nil(t, buildReservedResources("", "", ""))
	require.Equal(t,
		&v3.ReservedResources{CPU: "200m"},
		buildReservedResources("200m", "", ""),
	)
	require.Equal(t,
		&v3.ReservedResources{CPU: "200m", Memory: "512Mi", EphemeralStorage: "1Gi"},
		buildReservedResources("200m", "512Mi", "1Gi"),
	)
	require.Equal(t,
		&v3.ReservedResources{Memory: "512Mi"},
		buildReservedResources("", "512Mi", ""),
	)
}

func TestBuildCPUManager(t *testing.T) {
	require.Nil(t, buildCPUManager("", nil, ""))

	got := buildCPUManager("static", []string{"full-pcpus-only"}, "10s")
	require.NotNil(t, got)
	require.Equal(t, v3.CPUManagerPolicyStatic, got.Policy)
	require.Equal(t, []string{"full-pcpus-only"}, got.PolicyOptions)
	require.Equal(t, "10s", got.ReconcilePeriod)

	// A reconcile period alone is enough to build a CPU manager.
	got = buildCPUManager("", nil, "20s")
	require.NotNil(t, got)
	require.Equal(t, "", string(got.Policy))
	require.Equal(t, "20s", got.ReconcilePeriod)
}

func TestReservedResourcesOutput(t *testing.T) {
	// Unset resources render as nil (JSON null, table "n/a").
	require.Nil(t, reservedResourcesOutput(nil))

	// Set but empty resources render as an empty map.
	require.Equal(t, map[string]string{}, reservedResourcesOutput(&v3.ReservedResources{}))

	require.Equal(t,
		map[string]string{"cpu": "200m", "memory": "512Mi", "ephemeral_storage": "1Gi"},
		reservedResourcesOutput(&v3.ReservedResources{
			CPU: "200m", Memory: "512Mi", EphemeralStorage: "1Gi",
		}),
	)

	// Empty values are omitted from the map.
	require.Equal(t,
		map[string]string{"cpu": "200m"},
		reservedResourcesOutput(&v3.ReservedResources{CPU: "200m"}),
	)
}

func TestValidateCPUManagerPolicy(t *testing.T) {
	require.NoError(t, validateCPUManagerPolicy(""))
	require.NoError(t, validateCPUManagerPolicy("none"))
	require.NoError(t, validateCPUManagerPolicy("static"))
	require.Error(t, validateCPUManagerPolicy("bogus"))
}

func TestValidateCPUManagerPolicyOptions(t *testing.T) {
	require.NoError(t, validateCPUManagerPolicyOptions("static", []string{"full-pcpus-only"}))
	require.NoError(t, validateCPUManagerPolicyOptions("static", nil))
	// Options without any policy, or with a non-static policy, are rejected.
	require.Error(t, validateCPUManagerPolicyOptions("", []string{"full-pcpus-only"}))
	require.Error(t, validateCPUManagerPolicyOptions("none", []string{"full-pcpus-only"}))
	// No options is always fine.
	require.NoError(t, validateCPUManagerPolicyOptions("none", nil))
}

func TestValidateCPUManagerReconcilePeriod(t *testing.T) {
	require.NoError(t, validateCPUManagerReconcilePeriod(""))
	require.NoError(t, validateCPUManagerReconcilePeriod("10s"))
	require.NoError(t, validateCPUManagerReconcilePeriod("1m30s"))
	require.Error(t, validateCPUManagerReconcilePeriod("bogus"))
}
