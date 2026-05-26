package v1alpha1

import (
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/scheme"
)

var (
	// GroupVersion is the API group version.
	GroupVersion = schema.GroupVersion{
		Group:   "db.irfanali.dev",
		Version: "v1alpha1",
	}

	// SchemeBuilder is used to add Go types to the GroupVersion scheme.
	SchemeBuilder = &scheme.Builder{GroupVersion: GroupVersion}

	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)
