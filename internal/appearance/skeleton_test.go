package appearance

import "testing"

func TestCSSSkeletonIgnoresInsignificantWhitespace(t *testing.T) {
	same := [][2]string{
		{"a{color:red;--x:1}", "a { color: red; --x: 1; }"},
		{"a>b+c~d,e{color:red}", "a > b + c ~ d , e {\n  color : red ;\n}"},
		{"a{box-shadow:0 1px 2px rgb(1,2,3)!important}", "a { box-shadow: 0 1px 2px rgb( 1, 2, 3 ) !important; }"},
		{"@page{size:A5;@top-left{content:\"a  b\"}}", "@page {\n size: A5;\n @top-left { content: \"a  b\"; }\n}"},
		{"@media screen and (min-width:1px){a{color:red}}", "@media screen and (min-width: 1px) { a { color: red } }"},
		{"a{color:\x00;background:\x00}", "a { color: \x00 ; background : \x00 }"},
	}
	for _, p := range same {
		if x, y := cssSkeleton(p[0]), cssSkeleton(p[1]); x != y {
			t.Errorf("%q and %q differ:\n%q\n%q", p[0], p[1], x, y)
		}
	}
	different := [][2]string{
		{"a b{color:red}", "ab{color:red}"},
		{"a :hover{color:red}", "a:hover{color:red}"},
		{"a{border:1px solid red}", "a{border:1pxsolid red}"},
		{"a{width:calc(1px + 2px)}", "a{width:calc(1px+2px)}"},
		{"@media screen and (min-width:1px){}", "@media screen and(min-width:1px){}"},
		{"a{content:\"a b\"}", "a{content:\"a  b\"}"},
		{"a{color:red}", "a{color:blue}"},
	}
	for _, p := range different {
		if cssSkeleton(p[0]) == cssSkeleton(p[1]) {
			t.Errorf("%q and %q should differ: %q", p[0], p[1], cssSkeleton(p[0]))
		}
	}
}
