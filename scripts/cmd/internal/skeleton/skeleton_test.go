package skeleton

import "testing"

func TestGoDigestLocksSurfaceNotBodies(t *testing.T) {
	base := []byte("package x\n\ntype Service struct{}\n\nfunc (s *Service) Get() int { return 1 }\n\nfunc helper() {}\n")
	sameSurface := []byte("package x\n\nimport \"fmt\"\n\ntype Service struct{}\n\nfunc (s *Service) Get() int { println(fmt.Sprint()); return 2 }\n\nfunc helper() { panic(\"x\") }\n")
	changedSurface := []byte("package x\n\ntype Service struct{}\n\nfunc (s *Service) Get(id int64) int { return 1 }\n\nfunc helper() {}\n")
	a, err := Digest("a.go", base)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Digest("a.go", sameSurface)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("body/import/helper changes must not change the skeleton digest")
	}
	c, err := Digest("a.go", changedSurface)
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatal("exported signature change must change the skeleton digest")
	}
}

func TestTSAndVueDigests(t *testing.T) {
	a, err := Digest("a.ts", []byte("export type A = string\nexport const b = 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Digest("a.ts", []byte("export type A = string\nexport const b = 2\n"))
	if a != b {
		t.Fatal("export const initializer is implementation, not skeleton")
	}
	c, _ := Digest("a.ts", []byte("export type A = string\nexport const b = 1\nexport const c = 3\n"))
	if a == c {
		t.Fatal("added export must change the TS digest")
	}
	d, _ := Digest("a.ts", []byte("export const b = 1\nexport type A = string\n"))
	if a != d {
		t.Fatal("reordered exports must keep the same TS digest")
	}
	v1, _ := Digest("P.vue", []byte(`<template><PageScaffold contract-id="view.pages.x" /></template>`))
	v2, _ := Digest("P.vue", []byte(`<template><PageScaffold contract-id="view.pages.y" /></template>`))
	if v1 == v2 {
		t.Fatal("contract-id change must change the Vue digest")
	}
	if got, _ := Digest("notes.txt", []byte("x")); got != "" {
		t.Fatalf("unsupported extension digest = %q, want empty", got)
	}
}

func TestTSSkeletonCatchesMultilineShapeChanges(t *testing.T) {
	a, _ := Digest("a.ts", []byte("export interface Account {\n  id: number\n  name: string\n}\n"))
	b, _ := Digest("a.ts", []byte("export interface Account {\n  id: number\n  name: string | null\n}\n"))
	if a == b {
		t.Fatal("multi-line interface field change must change the TS digest")
	}
	fnBase := []byte("export function subscribe<K extends keyof AdminTopics>(\n  topic: K,\n  listener: (payload: PayloadOf<K>) => void,\n): () => void {\n  return () => {}\n}\n")
	fnBody := []byte("export function subscribe<K extends keyof AdminTopics>(\n  topic: K,\n  listener: (payload: PayloadOf<K>) => void,\n): () => void {\n  console.log(topic); return listener\n}\n")
	c, _ := Digest("a.ts", fnBase)
	d, _ := Digest("a.ts", fnBody)
	if c != d {
		t.Fatal("TS function body change must not change the skeleton digest")
	}
	fnSig := []byte("export function subscribe<K extends keyof AdminTopics>(\n  topic: K,\n): () => void {\n  return () => {}\n}\n")
	e, _ := Digest("a.ts", fnSig)
	if c == e {
		t.Fatal("multi-line TS function signature change must change the digest")
	}
	f, _ := Digest("a.ts", []byte("export {\n  Alpha,\n  Beta,\n} from './x'\n"))
	g, _ := Digest("a.ts", []byte("export {\n  Alpha,\n  Gamma,\n} from './x'\n"))
	if f == g {
		t.Fatal("multi-line export list change must change the digest")
	}
	h, err := Digest("a.ts", []byte("export function sortRoutesBySpecificity<T extends { path: string }>(routes: T[]): T[] {\n  return routes\n}\n"))
	if err != nil || h == "" {
		t.Fatalf("generic TS function digest = %q, %v", h, err)
	}
}

func TestTSConstObjectLiteralIsLocked(t *testing.T) {
	a, _ := Digest("routes.ts", []byte("export const adminRoutes = [\n  { id: 'a', path: '/a' },\n]\n"))
	b, _ := Digest("routes.ts", []byte("export const adminRoutes = [\n  { id: 'a', path: '/b' },\n]\n"))
	if a == b {
		t.Fatal("exported array literal contract data must be locked")
	}
	c, _ := Digest("routes.ts", []byte("export const handler = (x: number) => {\n  return x + 1\n}\n"))
	d, _ := Digest("routes.ts", []byte("export const handler = (x: number) => {\n  return x + 2\n}\n"))
	if c != d {
		t.Fatal("export const arrow implementation body must not be locked")
	}
}

func TestGoSkeletonGenericAndReordering(t *testing.T) {
	a, _ := Digest("a.go", []byte("package x\n\ntype Box[T any] struct{ Value T }\n\nfunc helper() {}\n"))
	b, _ := Digest("a.go", []byte("package x\n\nfunc helper() {}\n\ntype Box[T any] struct{ Value T }\n"))
	if a != b {
		t.Fatal("Go declaration reordering must keep the same skeleton digest")
	}
	c, _ := Digest("a.go", []byte("package x\n\ntype Box[K comparable] struct{ Value K }\n\nfunc helper() {}\n"))
	if a == c {
		t.Fatal("Go type parameter change must change the skeleton digest")
	}
}
