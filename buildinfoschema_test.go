package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	buildutils "github.com/jfrog/build-info-go/build/utils"
	"github.com/jfrog/build-info-go/entities"
	"github.com/jfrog/build-info-go/tests"
	"github.com/jfrog/build-info-go/utils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xeipuuv/gojsonschema"
)

func TestGoSchema(t *testing.T) {
	validateBuildInfoSchema(t, "go", filepath.Join("golang", "project"), func() {})
}

func TestMavenSchema(t *testing.T) {
	validateBuildInfoSchema(t, "mvn", filepath.Join("maven", "project"), func() {})
}

func TestNpmSchema(t *testing.T) {
	validateBuildInfoSchema(t, "npm", filepath.Join("npm", "project1", "npmv8"), func() {
		_, _, err := buildutils.RunNpmCmd("npm", "", []string{"install"}, &utils.NullLog{})
		assert.NoError(t, err)
	})
}

func TestYarnSchema(t *testing.T) {
	validateBuildInfoSchema(t, "yarn", filepath.Join("yarn", "v2", "project"), func() {})
}

func TestBuildInfoModuleSchema(t *testing.T) {
	schema, err := os.ReadFile("buildinfo-schema.json")
	require.NoError(t, err)

	t.Run("Gradle root module with null properties", func(t *testing.T) {
		// Gradle uses a typed nil map for the properties of its root module.
		var properties map[string]string
		content, err := json.Marshal(entities.BuildInfo{Modules: []entities.Module{{
			Id: "example:root:1.0", Type: entities.Gradle, Properties: properties,
		}}})
		require.NoError(t, err)
		require.Contains(t, string(content), `"properties":null`)

		result, err := gojsonschema.Validate(gojsonschema.NewBytesLoader(schema), gojsonschema.NewBytesLoader(content))
		require.NoError(t, err)
		assert.True(t, result.Valid(), result.Errors())
	})

	for _, tc := range []struct {
		name string
		json string
		path string
	}{
		{"modules is not an array", `{"modules":{}}`, "modules"},
		{"nested scopes must be strings", `{"modules":[{"dependencies":[{"scopes":[7]}]}]}`, "modules.0.dependencies.0.scopes.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := gojsonschema.Validate(gojsonschema.NewBytesLoader(schema), gojsonschema.NewStringLoader(tc.json))
			require.NoError(t, err)
			require.False(t, result.Valid())
			require.Len(t, result.Errors(), 1)
			assert.Equal(t, tc.path, result.Errors()[0].Field())
		})
	}
}

// Validate a build info schema for the input project.
// t              - The testing object
// commandName    - Command to run such as npm, yarn, mvn, and go
// pathInTestData - The path of the test project in testdata dir
// install        - Install the project, if needed
func validateBuildInfoSchema(t *testing.T, commandName, pathInTestData string, install func()) {
	// Load build-info schema
	schema, err := os.ReadFile("buildinfo-schema.json")
	assert.NoError(t, err)
	schemaLoader := gojsonschema.NewBytesLoader(schema)

	// Prepare test project
	cleanUp := prepareProject(t, pathInTestData, install)

	// Generate build-info
	buildInfoContent := generateBuildInfo(t, commandName)
	documentLoader := gojsonschema.NewBytesLoader(buildInfoContent)

	// Validate build-info schema
	result, err := gojsonschema.Validate(schemaLoader, documentLoader)
	assert.NoError(t, err)
	assert.True(t, result.Valid(), result.Errors())

	// Clean up
	cleanUp()
}

// Copy project from testdata to a temp directory and change dir to the temp dir.
// t              - The testing object
// pathInTestdata - The path of the test project in to the testdata dir
// install -      - Installs the project
// Returns a cleanup callback
func prepareProject(t *testing.T, pathInTestdata string, install func()) func() {
	wd, err := os.Getwd()
	assert.NoError(t, err)
	tempDir, cleanup := tests.CreateTestProject(t, filepath.Join("build", "testdata", pathInTestdata))
	assert.NoError(t, os.Chdir(tempDir))
	install()

	return func() {
		assert.NoError(t, os.Chdir(wd))
		cleanup()
	}
}

// Generate build-info by running "bi <commandName>" in the current working directory
// t              - The testing object
// commandName    - Command to run such as npm, yarn, mvn, and go
// Returns the buildinfo content
func generateBuildInfo(t *testing.T, commandName string) []byte {
	// Save old state
	oldArgs := os.Args
	oldStdout := os.Stdout

	// Create a commandOutput file
	commandOutput, err := os.CreateTemp("", "output")
	assert.NoError(t, err)

	defer func() {
		os.Stdout = oldStdout
		os.Args = oldArgs
		assert.NoError(t, commandOutput.Close())
		assert.NoError(t, os.Remove(commandOutput.Name()))
	}()

	// Execute command with output redirection to a temp file
	os.Stdout = commandOutput
	os.Args = []string{"bi", commandName}
	main()

	// Read output
	content, err := os.ReadFile(commandOutput.Name())
	assert.NoError(t, err)
	assert.NotEmpty(t, content)
	return content
}
