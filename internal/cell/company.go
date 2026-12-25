package cell

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Company is the ConfigMap in SystemNamespace whose key "name" is the
// company's name (#603): set at install or by an admin, read by apps as
// {{ .cell.company }}. A name to show, never an identifier: it changes.
const Company = "cell-company"

// ReadCompany is the company's name, "" while nobody set one.
func ReadCompany(ctx context.Context, c client.Reader) (string, error) {
	name, _, err := ReadCompanyProfile(ctx, c)
	return name, err
}

// ReadCompanyProfile is the company's name and its language
// (ReadCompanyLanguage), each "" while nobody set it.
func ReadCompanyProfile(ctx context.Context, c client.Reader) (name, language string, err error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Company}, &cm); err != nil && !apierrors.IsNotFound(err) {
		return "", "", err
	}
	// The installer writes it unchecked: the rule holds here too.
	name, why := CompanyName(cm.Data["name"])
	if why != "" {
		return "", "", fmt.Errorf("ConfigMap %s: %s", Company, why)
	}
	return name, LanguageOf(cm.Data[languageKey]), nil
}

// CompanyName checks a company's name: at most 100 characters, no control
// characters; "" clears it. It answers the name trimmed, or why not.
func CompanyName(s string) (string, string) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 100 {
		return "", "This name is too long | 100 characters are the most. | Make it shorter."
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return "", "This name has characters nobody can see | They came along when it was copied. | Type it again."
	}
	return s, ""
}
