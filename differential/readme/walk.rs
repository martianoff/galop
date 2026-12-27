use calc_parser::{parse_prog, walk, AssignNode, CalcListener, CalcVisitor, ProgNode, Terminal};

// A listener: walk calls enter_ and exit_ per rule and labeled alternative.
struct Targets(Vec<String>);

impl<'t> CalcListener<'t> for Targets {
    fn enter_assign(&mut self, node: AssignNode<'t>) {
        self.0.push(node.target().unwrap().text().to_string());
    }
}

// A visitor (galop -visitor): visit calls visit_ per rule and labeled
// alternative, as ANTLR's generated visitor does.
struct Printer;

impl<'t> CalcVisitor<'t> for Printer {
    type Output = String;

    fn default_result(&mut self) -> String {
        String::new()
    }

    fn aggregate_result(&mut self, aggregate: String, next: String) -> String {
        aggregate + &next
    }

    fn visit_terminal(&mut self, terminal: Terminal<'t>) -> String {
        terminal.text().to_string()
    }

    fn visit_prog(&mut self, node: ProgNode<'t>) -> String {
        let stats: Vec<String> = node.stat_all().map(|s| self.visit(s.node())).collect();
        stats.join("\n")
    }

    fn visit_assign(&mut self, node: AssignNode<'t>) -> String {
        let value = self.visit(node.value().unwrap().node());
        format!("{} := {}", node.target().unwrap().text(), value)
    }
}

fn main() {
    let tree = parse_prog("x = 1; y = x * 2;").unwrap();
    let mut targets = Targets(Vec::new());
    walk(&mut targets, tree.root());
    assert_eq!(targets.0, ["x", "y"]);
    assert_eq!(Printer.visit(tree.root().node()), "x := 1\ny := x*2");
}
