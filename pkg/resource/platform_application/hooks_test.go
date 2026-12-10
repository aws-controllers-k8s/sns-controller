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
	ackerr "github.com/aws-controllers-k8s/runtime/pkg/errors"
	ackrequeue "github.com/aws-controllers-k8s/runtime/pkg/requeue"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	svcapitypes "github.com/aws-controllers-k8s/sns-controller/apis/v1alpha1"
)

func newPlatformApplication(cred *string, ref *ackv1alpha1.SecretKeyReference) *resource {
	arn := ackv1alpha1.AWSResourceName("arn:aws:sns:us-west-2:123456789012:app/APNS/my-app")
	return &resource{ko: &svcapitypes.PlatformApplication{
		Spec: svcapitypes.PlatformApplicationSpec{
			Name:                        aws.String("my-app"),
			Platform:                    aws.String("APNS"),
			PlatformCredential:          cred,
			PlatformCredentialSecretRef: ref,
			PlatformPrincipal:           aws.String("principal"),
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

// buildCreateAndUpdate runs the same steps as the generated sdkCreate and
// sdkUpdate: build the request payload, then run the post_build_request hook.
func buildCreateAndUpdate(t *testing.T, rm *resourceManager, r *resource) (create, update map[string]string, createErr, updateErr error) {
	ctx := context.TODO()
	c, err := rm.newCreateRequestPayload(ctx, r)
	require.NoError(t, err)
	createErr = rm.setPlatformCredentialFromSecret(ctx, r, &c.Attributes)

	u, err := rm.newSetAttributesRequestPayload(r)
	require.NoError(t, err)
	updateErr = rm.setPlatformCredentialFromSecret(ctx, r, &u.Attributes)
	return c.Attributes, u.Attributes, createErr, updateErr
}

func TestSetPlatformCredentialFromSecret(t *testing.T) {
	ref := secretRef()
	rr := &mocktypes.AWSResourceReconciler{}
	rr.On("SecretValueFromReference", mock.Anything, ref).Return("s3cr3t", nil)
	rm := &resourceManager{rr: rr}

	create, update, createErr, updateErr := buildCreateAndUpdate(t, rm, newPlatformApplication(nil, ref))
	require.NoError(t, createErr)
	require.NoError(t, updateErr)
	assert.Equal(t, "s3cr3t", create["PlatformCredential"])
	assert.Equal(t, "principal", create["PlatformPrincipal"])
	assert.Equal(t, "s3cr3t", update["PlatformCredential"])
	assert.Equal(t, "principal", update["PlatformPrincipal"])
	rr.AssertNumberOfCalls(t, "SecretValueFromReference", 2)
}

func TestSetPlatformCredentialFromSecret_PlainStringUnchanged(t *testing.T) {
	rr := &mocktypes.AWSResourceReconciler{}
	rm := &resourceManager{rr: rr}

	create, update, createErr, updateErr := buildCreateAndUpdate(t, rm, newPlatformApplication(aws.String("plain"), nil))
	require.NoError(t, createErr)
	require.NoError(t, updateErr)
	assert.Equal(t, "plain", create["PlatformCredential"])
	assert.Equal(t, "plain", update["PlatformCredential"])
	rr.AssertNotCalled(t, "SecretValueFromReference", mock.Anything, mock.Anything)
}

func TestSetPlatformCredentialFromSecret_NilAttributesMap(t *testing.T) {
	ref := secretRef()
	rr := &mocktypes.AWSResourceReconciler{}
	rr.On("SecretValueFromReference", mock.Anything, ref).Return("s3cr3t", nil)
	rm := &resourceManager{rr: rr}

	var attrs map[string]string
	require.NoError(t, rm.setPlatformCredentialFromSecret(context.TODO(), newPlatformApplication(nil, ref), &attrs))
	assert.Equal(t, map[string]string{"PlatformCredential": "s3cr3t"}, attrs)
}

func TestSetPlatformCredentialFromSecret_BothSetIsTerminal(t *testing.T) {
	rr := &mocktypes.AWSResourceReconciler{}
	rm := &resourceManager{rr: rr}

	_, _, createErr, updateErr := buildCreateAndUpdate(t, rm, newPlatformApplication(aws.String("plain"), secretRef()))
	for _, err := range []error{createErr, updateErr} {
		require.Error(t, err)
		var terminal *ackerr.TerminalError
		assert.True(t, errors.As(err, &terminal), "expected TerminalError, got %T", err)
	}
	rr.AssertNotCalled(t, "SecretValueFromReference", mock.Anything, mock.Anything)
}

func TestSetPlatformCredentialFromSecret_MissingSecretRequeues(t *testing.T) {
	ref := secretRef()
	rr := &mocktypes.AWSResourceReconciler{}
	rr.On("SecretValueFromReference", mock.Anything, ref).Return("", errors.New("secrets \"apns-credentials\" not found"))
	rm := &resourceManager{rr: rr}

	_, _, createErr, updateErr := buildCreateAndUpdate(t, rm, newPlatformApplication(nil, ref))
	for _, err := range []error{createErr, updateErr} {
		require.Error(t, err)
		var requeue *ackrequeue.RequeueNeeded
		assert.True(t, errors.As(err, &requeue), "expected RequeueNeeded, got %T", err)
	}
}
