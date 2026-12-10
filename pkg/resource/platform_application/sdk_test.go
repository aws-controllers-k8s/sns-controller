// Copyright Amazon.com Inc. or its affiliates. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License"). You may
// not use this file except in compliance with the License. A copy of the
// License is located at
//
//     http://aws.amazon.com/apache2.0/
//
// or in the "license" file accompanying this file. This file is distributed
// on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either
// express or implied. See the License for the specific language governing
// permissions and limitations under the License.

package platform_application

import (
	"context"
	"errors"
	"testing"

	ackv1alpha1 "github.com/aws-controllers-k8s/runtime/apis/core/v1alpha1"
	mocktypes "github.com/aws-controllers-k8s/runtime/mocks/pkg/types"
	ackrequeue "github.com/aws-controllers-k8s/runtime/pkg/requeue"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	svcapitypes "github.com/aws-controllers-k8s/sns-controller/apis/v1alpha1"
)

func newPlatformApplication(cred *ackv1alpha1.SecretKeyReference) *resource {
	arn := ackv1alpha1.AWSResourceName("arn:aws:sns:us-west-2:123456789012:app/APNS/my-app")
	return &resource{ko: &svcapitypes.PlatformApplication{
		Spec: svcapitypes.PlatformApplicationSpec{
			Name:               aws.String("my-app"),
			Platform:           aws.String("APNS"),
			PlatformCredential: cred,
			PlatformPrincipal:  aws.String("principal"),
		},
		Status: svcapitypes.PlatformApplicationStatus{
			ACKResourceMetadata: &ackv1alpha1.ResourceMetadata{ARN: &arn},
		},
	}}
}

func secretRef() *ackv1alpha1.SecretKeyReference {
	return &ackv1alpha1.SecretKeyReference{
		SecretReference: corev1.SecretReference{Name: "apns-credentials", Namespace: "my-namespace"},
		Key:             "privateKey",
	}
}

func TestRequestPayloads_ReadPlatformCredentialFromSecret(t *testing.T) {
	ref := secretRef()
	rr := &mocktypes.AWSResourceReconciler{}
	rr.On("SecretValueFromReference", mock.Anything, ref).Return("s3cr3t", nil)
	rm := &resourceManager{rr: rr}
	r := newPlatformApplication(ref)

	create, err := rm.newCreateRequestPayload(context.TODO(), r)
	require.NoError(t, err)
	assert.Equal(t, "s3cr3t", create.Attributes["PlatformCredential"])
	assert.Equal(t, "principal", create.Attributes["PlatformPrincipal"])

	set, err := rm.newSetAttributesRequestPayload(context.TODO(), r)
	require.NoError(t, err)
	assert.Equal(t, "s3cr3t", set.Attributes["PlatformCredential"])
	assert.Equal(t, "principal", set.Attributes["PlatformPrincipal"])

	rr.AssertNumberOfCalls(t, "SecretValueFromReference", 2)
}

func TestRequestPayloads_NoPlatformCredential(t *testing.T) {
	rr := &mocktypes.AWSResourceReconciler{}
	rm := &resourceManager{rr: rr}
	r := newPlatformApplication(nil)

	create, err := rm.newCreateRequestPayload(context.TODO(), r)
	require.NoError(t, err)
	_, ok := create.Attributes["PlatformCredential"]
	assert.False(t, ok)
	rr.AssertNotCalled(t, "SecretValueFromReference", mock.Anything, mock.Anything)
}

func TestRequestPayloads_MissingSecretRequeues(t *testing.T) {
	ref := secretRef()
	rr := &mocktypes.AWSResourceReconciler{}
	rr.On("SecretValueFromReference", mock.Anything, ref).Return("", errors.New("secrets \"apns-credentials\" not found"))
	rm := &resourceManager{rr: rr}
	r := newPlatformApplication(ref)

	for name, build := range map[string]func() error{
		"create": func() error { _, err := rm.newCreateRequestPayload(context.TODO(), r); return err },
		"update": func() error { _, err := rm.newSetAttributesRequestPayload(context.TODO(), r); return err },
	} {
		err := build()
		require.Error(t, err, name)
		var requeue *ackrequeue.RequeueNeeded
		assert.True(t, errors.As(err, &requeue), "%s: expected RequeueNeeded, got %T", name, err)
	}
}

func TestDelta_IgnoresPlatformCredential(t *testing.T) {
	a := newPlatformApplication(secretRef())
	other := secretRef()
	other.Key = "otherKey"
	b := newPlatformApplication(other)

	delta := newResourceDelta(a, b)
	assert.False(t, delta.DifferentAt("Spec.PlatformCredential"))
}
