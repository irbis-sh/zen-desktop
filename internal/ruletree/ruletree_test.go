package ruletree

import "testing"

func TestInsert(t *testing.T) {
	t.Parallel()

	t.Run("non-initial domain boundary is rejected", func(t *testing.T) {
		t.Parallel()

		tr := New[string]()
		tr.Insert("a||b", "a||b")

		if len(tr.root.edges) != 0 {
			t.Fatal("expected tr.root.edges to be empty")
		}
	})

	t.Run("duplicate values", func(t *testing.T) {
		t.Parallel()

		tr := New[string]()
		tr.Insert("||example.com/ads/*", "R1a")

		tr.Insert("||example.com/ads/*", "R1b")

		got := tr.Get("http://example.com/ads/x")
		set := asSet(got)
		if _, ok := set["R1a"]; !ok {
			t.Fatalf("missing R1a in %v", got)
		}
		if _, ok := set["R1b"]; !ok {
			t.Fatalf("missing R1b in %v", got)
		}
	})
}

func TestPatternMatching(t *testing.T) {
	t.Parallel()

	t.Run("wildcard matching", func(t *testing.T) {
		t.Parallel()

		t.Run("zero chars", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("ab*cd", "ab*cd")

			got := tr.Get("abcd")
			want := []string{"ab*cd"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("multiple chars", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("a*c", "a*c")

			got := tr.Get("abbbbbc")
			want := []string{"a*c"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("version wildcard", func(t *testing.T) {
			t.Parallel()

			t.Run("v1", func(t *testing.T) {
				t.Parallel()

				tr := New[string]()
				tr.Insert("example.com/api/v*", "example.com/api/v*")

				got := tr.Get("https://example.com/api/v1")
				want := []string{"example.com/api/v*"}
				if !equalSets(got, want) {
					t.Fatalf("got=%v, want=%v", got, want)
				}
			})

			t.Run("multiple rules", func(t *testing.T) {
				t.Parallel()

				tr := New[string]()
				tr.Insert("example.com/api/v*", "example.com/api/v*")

				tr.Insert("example.com/api/v*/endpoint", "example.com/api/v*/endpoint")

				got := tr.Get("https://example.com/api/v2/endpoint")
				want := []string{"example.com/api/v*", "example.com/api/v*/endpoint"}
				if !equalSets(got, want) {
					t.Fatalf("got=%v, want=%v", got, want)
				}
			})

			t.Run("incomplete match", func(t *testing.T) {
				t.Parallel()

				tr := New[string]()
				tr.Insert("example.com/api/v*/endpoint", "example.com/api/v*/endpoint")

				got := tr.Get("https://example.com/api/v2/test")
				want := []string{}
				if !equalSets(got, want) {
					t.Fatalf("got=%v, want=%v", got, want)
				}
			})
		})

		t.Run("branching", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("e*", "e*")
			tr.Insert("e*|", "e*|")
			tr.Insert("e*^a", "e*^a")

			got := tr.Get("https://example.com")
			want := []string{"e*", "e*|"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})
	})

	t.Run("separator matching", func(t *testing.T) {
		t.Parallel()

		t.Run("query parameter", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("ads^", "ads^")

			got := tr.Get("http://example.com/ads?x=1")
			want := []string{"ads^"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("multiple subsequent separators", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("ads^", "ads^")

			got := tr.Get("http://example.com/ads/?x=1")
			want := []string{"ads^"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("end of address", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("ads^", "ads^")

			got := tr.Get("http://example.com/ads")
			want := []string{"ads^"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("letters", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("ads^", "ads^")

			got := tr.Get("http://example.com/adsx")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})
	})

	t.Run("anchor matching", func(t *testing.T) {
		t.Parallel()

		t.Run("beginning of address", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("|http://example.org", "|http://example.org")

			got := tr.Get("http://example.org/page")
			want := []string{"|http://example.org"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("middle of address", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("|http://example.org", "|http://example.org")

			got := tr.Get("http://domain.com/?url=http://example.org")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("exact suffix", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert(".com/b.js|", ".com/b.js|")

			got := tr.Get("http://example.com/b.js")
			want := []string{".com/b.js|"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("trailing chars", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("/ads/targeted|", "/ads/targeted|")

			got := tr.Get("http://example.com/ads/targeted/extra")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})
	})

	// A URL can contain "*", "^" and "|", e.g. "?family=A|B". Each case builds
	// a node with an edge to the special token, so the URL's character selects
	// that edge.
	t.Run("special characters in a URL", func(t *testing.T) {
		t.Parallel()

		t.Run("| doesn't match an end anchor", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("/foo|", "/foo|")
			tr.Insert("/foobar", "/foobar")

			got := tr.Get("http://example.com/foo|bar")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("^ doesn't match a separator", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("/foo^", "/foo^")
			tr.Insert("/foobar", "/foobar")

			got := tr.Get("http://example.com/foo^bar")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("^ doesn't match a separator after a wildcard", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("/a*", "/a*")
			tr.Insert("/a*^x", "/a*^x")

			got := tr.Get("http://example.com/a^x")
			want := []string{"/a*"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("* matches a wildcard rule once", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("/a*", "/a*")
			tr.Insert("/ab", "/ab")

			got := tr.Get("http://example.com/a*")
			want := []string{"/a*"}
			if len(got) != len(want) || !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})
	})

	t.Run("domain boundary matching", func(t *testing.T) {
		t.Parallel()

		t.Run("main domain", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com/ads", "||example.com/ads")

			got := tr.Get("http://example.com/ads")
			want := []string{"||example.com/ads"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("lookalike domain", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com/ads", "||example.com/ads")

			got := tr.Get("http://notexample.com/ads")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("subdomain", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com/ads", "||example.com/ads")

			got := tr.Get("https://sub.example.com/ads")
			want := []string{"||example.com/ads"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("lookalike subdomain", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com/ads", "||example.com/ads")

			got := tr.Get("https://sub.bexample.com/ads")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("wss protocol", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com/ads", "||example.com/ads")

			got := tr.Get("wss://example.com/ads")
			want := []string{"||example.com/ads"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})
	})

	t.Run("domain boundary with separator", func(t *testing.T) {
		t.Parallel()

		t.Run("plain host", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com^", "||example.com^")

			got := tr.Get("https://sub.example.com")
			want := []string{"||example.com^"}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("host with path", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com^", "||example.com^")

			got := tr.Get("https://sub.example.com/path")
			want := []string{"||example.com^"}

			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("different domain", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			tr.Insert("||example.com^", "||example.com^")

			got := tr.Get("https://badexample.com/")
			want := []string{}
			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})
	})

	t.Run("empty pattern is ignored", func(t *testing.T) {
		t.Parallel()

		tr := New[string]()
		tr.Insert("", "")

		got := tr.Get("https://example.com")
		want := []string{}

		if !equalSets(got, want) {
			t.Fatalf("got=%v, want=%v", got, want)
		}
	})

	t.Run("complex rule intersections", func(t *testing.T) {
		t.Parallel()

		t.Run("set 1", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			rules := []string{
				"||example.com/*",
				"||example.com/ads/*",
				"|http://example.com/ads/top",
				"|https://example.com/ads/bottom",
				"/ads/*",
				"*/top*",
				"ads^",
				"swf|",
				"|https://sub.example.com/strict|",
			}

			for _, rule := range rules {
				tr.Insert(rule, rule)
			}

			got := tr.Get("http://sub.example.com/ads/top?x=1")
			want := []string{
				"||example.com/*",
				"||example.com/ads/*",
				"*/top*",
				"/ads/*",
				"ads^",
			}

			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})

		t.Run("set 2", func(t *testing.T) {
			t.Parallel()

			tr := New[string]()
			rules := []string{
				"||example.com^",
				"||example.com/ads/*",
				"||example.net^",
				"|https://example.com/login",
				"|https://sub.example.com/strict|",
				"str",
				".com*ct",
				".com*co",
				".com*tt",
			}

			for _, rule := range rules {
				tr.Insert(rule, rule)
			}

			got := tr.Get("https://sub.example.com/strict")
			want := []string{
				"||example.com^",
				"|https://sub.example.com/strict|",
				"str",
				".com*ct",
			}

			if !equalSets(got, want) {
				t.Fatalf("got=%v, want=%v", got, want)
			}
		})
	})

	t.Run("testdata", func(t *testing.T) {
		t.Parallel()

		t.Run("adsdelivery", func(t *testing.T) {
			t.Parallel()

			tr := buildTestTree(t)

			got := tr.Get("https://example.com/adsdelivery/test")
			want := []string{"/adsdelivery/*"} // easylist.txt#L218
			if !equalSets(got, want) {
				t.Errorf("got=%v, want=%v", got, want)
			}
		})

		t.Run("geodator", func(t *testing.T) {
			t.Parallel()

			tr := buildTestTree(t)

			got := tr.Get("https://geodator.com/geo.php?ip=localhost")
			want := []string{
				"/geo.php?",       // easyprivacy.txt#L1044
				"||geodator.com^", // easylist.txt#L14474
			}
			if !equalSets(got, want) {
				t.Errorf("got=%v, want=%v", got, want)
			}
		})

		t.Run("doubleclick", func(t *testing.T) {
			t.Parallel()

			tr := buildTestTree(t)

			got := tr.Get("https://g.doubleclick.com/statscounter/script.js?id=GTM-123&pagegroup=test&url=zenprivacy.net")
			want := []string{
				"||doubleclick.com^", // easylist.txt#L39723
				"/statscounter/*",    // easyprivacy.txt#L2235
				"&pagegroup=*&url=",  // easyprivacy.txt#L2937
				".js?id=GTM-",        // easyprivacy.txt#L2950
			}
			if !equalSets(got, want) {
				t.Errorf("got=%v, want=%v", got, want)
			}
		})

		t.Run("gtm", func(t *testing.T) {
			t.Parallel()

			tr := buildTestTree(t)

			got := tr.Get("http://gtm.example.net/t/id.js?st=321")
			want := []string{"://gtm.*.js?st="} // easyprivacy.txt#L2957
			if !equalSets(got, want) {
				t.Errorf("got=%v, want=%v", got, want)
			}
		})
	})
}

// TestWildcardWalksDoNotAllocate guards against a traverser created inside the
// walk, which escapes to the heap once per nested walk. Every walk from the
// root reaches the node for the leading "*", and its traverseWildcardTail
// starts a nested walk wherever one of the node's child edges could begin: at
// each later ".", "/" and "b" in the URL, and at each separator for the "^" in
// "*^akira". On this tree that would be about 330 allocations per Get. If a Go
// release starts moving the shared traverser to the heap, the fallback is to
// drop traverser and pass the result slice down and back, the way append does.
//
// It doesn't call t.Parallel, because AllocsPerRun counts the allocations of
// the whole process.
func TestWildcardWalksDoNotAllocate(t *testing.T) {
	tr := New[string]()
	for _, p := range []string{"*.gif", "*/tags/*akira.js", "*bet*.jpg", "*^akira"} {
		tr.Insert(p, p)
	}
	// No pattern matches, so Get has no result slice to allocate.
	const url = "https://cdn.example.com/static/js/vendor.bundle.js?v=1.2.3&b=4"
	if got := tr.Get(url); len(got) != 0 {
		t.Fatalf("Get(%q) = %v, want no matches", url, got)
	}

	allocs := testing.AllocsPerRun(100, func() {
		tr.Get(url)
	})
	if allocs != 0 {
		t.Errorf("Get allocated %v times per run, want 0", allocs)
	}
}

func buildTestTree(t *testing.T) *Tree[string] {
	t.Helper()

	tr := New[string]()
	for _, list := range []string{"testdata/easylist.txt", "testdata/easyprivacy.txt"} {
		for _, line := range readLines(t, list) {
			tr.Insert(line, line)
		}
	}
	return tr
}

func asSet(xs []string) map[string]struct{} {
	m := make(map[string]struct{}, len(xs))
	for _, x := range xs {
		m[x] = struct{}{}
	}
	return m
}

func equalSets(a, b []string) bool {
	am := asSet(a)
	bm := asSet(b)
	if len(am) != len(bm) {
		return false
	}
	for k := range am {
		if _, ok := bm[k]; !ok {
			return false
		}
	}
	return true
}
