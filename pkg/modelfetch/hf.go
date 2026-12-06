package modelfetch

import (
	"fmt"
	"net/url"
	"path"
	"strings"
)

// ResolvedTarget holds the download URL and suggested filename.
type ResolvedTarget struct {
	URL      string
	Filename string
}

// ResolveModelIdentifier resolves a model identifier, Hugging Face repo shorthand,
// or direct URL into an HTTP download URL and filename.
func ResolveModelIdentifier(raw string) (ResolvedTarget, error) {
	return ResolveModelIdentifierWithVariant(raw, "")
}

// ResolveModelIdentifierWithVariant resolves a model identifier with an optional hardware/runtime variant
// (e.g. "gpu", "cpu", "web").
func ResolveModelIdentifierWithVariant(raw string, variant string) (ResolvedTarget, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ResolvedTarget{}, fmt.Errorf("modelfetch: empty model identifier")
	}

	// 1. Direct HTTP/HTTPS URL
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		parsed, err := url.Parse(raw)
		if err != nil {
			return ResolvedTarget{}, fmt.Errorf("modelfetch: invalid URL %q: %w", raw, err)
		}
		filename := path.Base(parsed.Path)
		if filename == "" || filename == "/" || filename == "." || filename == ".." {
			filename = "model.litertlm"
		}

		lowerName := strings.ToLower(filename)
		if v := strings.ToLower(variant); (v == "gpu" || v == "web") &&
			strings.HasSuffix(lowerName, ".litertlm") &&
			!strings.Contains(lowerName, "-"+v) {
			filename = filename[:len(filename)-len(".litertlm")] + "-" + v + ".litertlm"
			dir := path.Dir(parsed.Path)
			if dir == "." || dir == "/" {
				parsed.Path = "/" + filename
			} else {
				parsed.Path = dir + "/" + filename
			}
		}

		return ResolvedTarget{
			URL:      parsed.String(),
			Filename: filename,
		}, nil
	}

	// 2. Strip optional "hf:" prefix
	clean := strings.TrimPrefix(raw, "hf:")

	// 3. Check for colon-delimited format: repo:filename or repo:variant (e.g. repo:gpu or repo:model.litertlm)
	if before, after, ok := strings.Cut(clean, ":"); ok && !strings.Contains(after, ":") {
		repoPart := strings.Trim(before, "/")
		spec := strings.TrimSpace(after)
		if repoPart != "" && spec != "" {
			// If spec is a variant keyword like "gpu", "cpu", "web"
			switch strings.ToLower(spec) {
			case "gpu", "cpu", "web":
				return resolveRepoWithVariant(repoPart, strings.ToLower(spec))
			default:
				// Specific filename or repo-relative subpath (e.g. "model.litertlm" or "sub/model.litertlm").
				if strings.Contains(spec, `\`) || hasDotDotSegment(spec) {
					return ResolvedTarget{}, fmt.Errorf("modelfetch: invalid file specification %q", spec)
				}
				relPath := path.Clean(strings.TrimLeft(spec, "/"))
				if relPath == "." || relPath == ".." || strings.HasPrefix(relPath, "../") {
					return ResolvedTarget{}, fmt.Errorf("modelfetch: invalid file specification %q", spec)
				}
				if !strings.HasSuffix(strings.ToLower(relPath), ".litertlm") {
					relPath += ".litertlm"
				}
				repo := repoPart
				if !strings.Contains(repo, "/") {
					repo = "litert-community/" + repo
				}
				return ResolvedTarget{
					URL:      fmt.Sprintf("https://huggingface.co/%s/resolve/main/%s", repo, relPath),
					Filename: path.Base(relPath),
				}, nil
			}
		}
	}

	// 4. Check for format: repo_owner/repo_name/.../filename.litertlm (3+ slash parts ending in .litertlm)
	slashParts := strings.Split(clean, "/")
	if len(slashParts) >= 3 && strings.HasSuffix(strings.ToLower(slashParts[len(slashParts)-1]), ".litertlm") {
		if slashParts[0] == "" || slashParts[1] == "" || hasDotDotSegment(clean) {
			return ResolvedTarget{}, fmt.Errorf("modelfetch: invalid model path %q", raw)
		}
		for _, seg := range slashParts[2:] {
			if seg == "" || seg == "." || seg == ".." {
				return ResolvedTarget{}, fmt.Errorf("modelfetch: invalid model path %q", raw)
			}
		}
		repo := slashParts[0] + "/" + slashParts[1]
		relPath := strings.Join(slashParts[2:], "/")
		filename := slashParts[len(slashParts)-1]
		return ResolvedTarget{
			URL:      fmt.Sprintf("https://huggingface.co/%s/resolve/main/%s", repo, relPath),
			Filename: filename,
		}, nil
	}

	// 5. Check for 2-part repo: repo_owner/model_or_repo
	if len(slashParts) == 2 {
		return resolveOwnerRepo(slashParts[0], slashParts[1], variant)
	}

	// 6. 1-part shorthand: e.g. "gemma-4-E4B-it", "gemma-4-E4B-it-gpu", or "gemma3-1b-it-int4"
	if len(slashParts) == 1 {
		return resolveShorthand(slashParts[0], variant)
	}

	return ResolvedTarget{}, fmt.Errorf("modelfetch: unparseable model identifier %q", raw)
}

func resolveRepoWithVariant(repo string, variant string) (ResolvedTarget, error) {
	slashParts := strings.Split(repo, "/")
	if len(slashParts) == 2 {
		return resolveOwnerRepo(slashParts[0], slashParts[1], variant)
	}
	return resolveShorthand(repo, variant)
}

func resolveOwnerRepo(owner, rawModel string, variant string) (ResolvedTarget, error) {
	if len(rawModel) >= len(".litertlm") && strings.EqualFold(rawModel[len(rawModel)-len(".litertlm"):], ".litertlm") {
		rawModel = rawModel[:len(rawModel)-len(".litertlm")]
	}

	// Detect embedded variant in model name if not overridden (e.g. gemma-4-E4B-it-gpu)
	effectiveVariant := variant
	if effectiveVariant == "" && len(rawModel) >= 4 {
		suffix := strings.ToLower(rawModel[len(rawModel)-4:])
		if suffix == "-gpu" || suffix == "-cpu" {
			effectiveVariant = suffix[1:]
			rawModel = rawModel[:len(rawModel)-4]
		}
	}

	repo := rawModel
	var baseFile string

	if owner == "litert-community" {
		// In litert-community:
		// Repos ending in -litert-lm (e.g. gemma-4-E4B-it-litert-lm) contain files named gemma-4-E4B-it.litertlm
		if strings.HasSuffix(rawModel, "-litert-lm") {
			repo = rawModel
			baseFile = strings.TrimSuffix(rawModel, "-litert-lm")
		} else {
			// Shorthand under litert-community like gemma-4-E4B-it or medgemma-2-e4b-it
			baseFile = rawModel
			lower := strings.ToLower(rawModel)
			if strings.HasPrefix(lower, "gemma-4-") || strings.HasPrefix(lower, "gemma4-") || strings.HasPrefix(lower, "medgemma-2-") {
				repo = rawModel + "-litert-lm"
			} else {
				repo = rawModel
			}
		}
	} else {
		baseFile = rawModel
	}

	filename := baseFile
	if strings.EqualFold(effectiveVariant, "gpu") && !strings.HasSuffix(filename, "-gpu") {
		filename += "-gpu"
	}
	if strings.EqualFold(effectiveVariant, "web") && !strings.HasSuffix(filename, "-web") {
		filename += "-web"
	}
	filename += ".litertlm"

	return ResolvedTarget{
		URL:      fmt.Sprintf("https://huggingface.co/%s/%s/resolve/main/%s", owner, repo, filename),
		Filename: filename,
	}, nil
}

func resolveShorthand(rawModel string, variant string) (ResolvedTarget, error) {
	return resolveOwnerRepo("litert-community", rawModel, variant)
}

func hasDotDotSegment(p string) bool {
	for seg := range strings.SplitSeq(strings.ReplaceAll(p, `\`, "/"), "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}
