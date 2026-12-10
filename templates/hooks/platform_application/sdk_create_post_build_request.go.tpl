	if err := rm.setPlatformCredentialFromSecret(ctx, desired, &input.Attributes); err != nil {
		return nil, err
	}
