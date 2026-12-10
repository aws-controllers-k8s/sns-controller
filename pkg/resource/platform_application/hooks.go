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

	ackerr "github.com/aws-controllers-k8s/runtime/pkg/errors"
	ackrequeue "github.com/aws-controllers-k8s/runtime/pkg/requeue"
)

const platformCredentialAttribute = "PlatformCredential"

var errPlatformCredentialConflict = ackerr.NewTerminalError(errors.New(
	"spec.platformCredential and spec.platformCredentialSecretRef are mutually exclusive; set only one",
))

// setPlatformCredentialFromSecret reads the value referenced by
// Spec.PlatformCredentialSecretRef and sets it as the PlatformCredential
// attribute of a CreatePlatformApplication or SetPlatformApplicationAttributes
// request. It does nothing when no Secret reference is set.
func (rm *resourceManager) setPlatformCredentialFromSecret(
	ctx context.Context,
	r *resource,
	attrs *map[string]string,
) error {
	ref := r.ko.Spec.PlatformCredentialSecretRef
	if ref == nil {
		return nil
	}
	if r.ko.Spec.PlatformCredential != nil {
		return errPlatformCredentialConflict
	}
	value, err := rm.rr.SecretValueFromReference(ctx, ref)
	if err != nil {
		return ackrequeue.Needed(err)
	}
	if value == "" {
		return nil
	}
	if *attrs == nil {
		*attrs = map[string]string{}
	}
	(*attrs)[platformCredentialAttribute] = value
	return nil
}
