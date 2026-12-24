// Copyright 2024 Alexandre Mahdhaoui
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
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

func checkImages(ctx context.Context, containerEngine string, images []ImageSource) error {
	for _, image := range images {
		parsed := ParseImageName(image.Name)
		if parsed.Type == ImageTypeLocal {
			if err := exec.CommandContext(ctx, containerEngine, "inspect", "--type=image", parsed.ImageName).Run(); err != nil {
				return fmt.Errorf("looking up local image %q in %s, build it before the environment: %w", parsed.ImageName, containerEngine, err)
			}
		}

		if hasBasicAuth(image) {
			if _, err := resolveBasicAuth(image.BasicAuth); err != nil {
				return fmt.Errorf("image %q: %w", image.Name, err)
			}
		}
	}

	return nil
}

func pushImages(ctx context.Context, images []ImageSource, run registryRun, to registryEndpoint) error {
	if len(images) == 0 {
		return nil
	}

	address, stop, err := forwardRegistry(ctx, run.KubeconfigPath, run.Namespace)
	if err != nil {
		return err
	}
	defer stop()

	to.ForwardedTo = address

	for _, image := range images {
		parsed := ParseImageName(image.Name)
		if parsed.Type == ImageTypeRemote {
			if err := pullRemoteImage(ctx, run.ContainerEngine, image, parsed); err != nil {
				return err
			}
		}

		if err := pushImage(ctx, run.ContainerEngine, parsed.ImageName, run.TmpDir, to); err != nil {
			return err
		}

		log.Printf("Pushed image %s/%s", to.Host, parsed.ImageName)
	}

	return nil
}

func pullRemoteImage(ctx context.Context, containerEngine string, image ImageSource, parsed ParsedImage) error {
	if hasBasicAuth(image) {
		credentials, err := resolveBasicAuth(image.BasicAuth)
		if err != nil {
			return fmt.Errorf("image %q: %w", image.Name, err)
		}

		login := exec.CommandContext(ctx, containerEngine, "login", parsed.Registry,
			"--username", credentials.Username, "--password-stdin")
		login.Stdin = strings.NewReader(credentials.Password)

		if answer, err := login.CombinedOutput(); err != nil {
			return fmt.Errorf("logging in to %s: %w: %s", parsed.Registry, err, strings.TrimSpace(string(answer)))
		}
	}

	pull := exec.CommandContext(ctx, containerEngine, "pull", image.Name)
	pull.Stdout = os.Stderr
	pull.Stderr = os.Stderr

	if err := pull.Run(); err != nil {
		return fmt.Errorf("pulling image %q: %w", image.Name, err)
	}

	return nil
}

func resolveBasicAuth(auth BasicAuth) (Credentials, error) {
	username, usernameErr := ResolveValueFrom(auth.Username, "username")
	password, passwordErr := ResolveValueFrom(auth.Password, "password")

	return Credentials{Username: username, Password: password}, errors.Join(usernameErr, passwordErr)
}
