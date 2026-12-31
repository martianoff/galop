grammar Statements;

// A guard for the generation time of grammars shaped like T-SQL's: a hundred
// kinds of statement with no separator between them, some ending in optional
// clauses, and names that may be any of hundreds of keywords, those that
// start statements included. A keyword after such a statement goes on in its
// clause or starts any of the statements, so each clause's decisions build a
// tree over the first three tokens of every statement (see analysisBudget in
// analysis/lookahead.gala).

prog : stmt* EOF ;
stmt : s0 | s1 | s2 | s3 | s4 | s5 | s6 | s7 | simple ;
s0 : 'K000' word ('K108' expr | word+)? opts? ;
s1 : 'K001' word ('K109' expr | word+)? opts? ;
s2 : 'K002' word ('K110' expr | word+)? opts? ;
s3 : 'K003' word ('K111' expr | word+)? opts? ;
s4 : 'K004' word ('K112' expr | word+)? opts? ;
s5 : 'K005' word ('K113' expr | word+)? opts? ;
s6 : 'K006' word ('K114' expr | word+)? opts? ;
s7 : 'K007' word ('K115' expr | word+)? opts? ;
simple
     : 'K008' name ('with' word 'K000'? | 'K003' expr)?
     | 'K009' name ('with' word 'K007'? | 'K008' expr)?
     | 'K010' name ('with' word 'K014'? | 'K013' expr)?
     | 'K011' name ('with' word 'K021'? | 'K018' expr)?
     | 'K012' name ('with' word 'K028'? | 'K023' expr)?
     | 'K013' name ('with' word 'K035'? | 'K028' expr)?
     | 'K014' name ('with' word 'K042'? | 'K033' expr)?
     | 'K015' name ('with' word 'K049'? | 'K038' expr)?
     | 'K016' name ('with' word 'K056'? | 'K043' expr)?
     | 'K017' name ('with' word 'K063'? | 'K048' expr)?
     | 'K018' name ('with' word 'K070'? | 'K053' expr)?
     | 'K019' name ('with' word 'K077'? | 'K058' expr)?
     | 'K020' name ('with' word 'K084'? | 'K063' expr)?
     | 'K021' name ('with' word 'K091'? | 'K068' expr)?
     | 'K022' name ('with' word 'K098'? | 'K073' expr)?
     | 'K023' name ('with' word 'K105'? | 'K078' expr)?
     | 'K024' name ('with' word 'K112'? | 'K083' expr)?
     | 'K025' name ('with' word 'K119'? | 'K088' expr)?
     | 'K026' name ('with' word 'K126'? | 'K093' expr)?
     | 'K027' name ('with' word 'K133'? | 'K098' expr)?
     | 'K028' name ('with' word 'K140'? | 'K103' expr)?
     | 'K029' name ('with' word 'K147'? | 'K108' expr)?
     | 'K030' name ('with' word 'K154'? | 'K113' expr)?
     | 'K031' name ('with' word 'K161'? | 'K118' expr)?
     | 'K032' name ('with' word 'K168'? | 'K123' expr)?
     | 'K033' name ('with' word 'K175'? | 'K128' expr)?
     | 'K034' name ('with' word 'K182'? | 'K133' expr)?
     | 'K035' name ('with' word 'K189'? | 'K138' expr)?
     | 'K036' name ('with' word 'K196'? | 'K143' expr)?
     | 'K037' name ('with' word 'K203'? | 'K148' expr)?
     | 'K038' name ('with' word 'K210'? | 'K153' expr)?
     | 'K039' name ('with' word 'K217'? | 'K158' expr)?
     | 'K040' name ('with' word 'K224'? | 'K163' expr)?
     | 'K041' name ('with' word 'K231'? | 'K168' expr)?
     | 'K042' name ('with' word 'K238'? | 'K173' expr)?
     | 'K043' name ('with' word 'K245'? | 'K178' expr)?
     | 'K044' name ('with' word 'K252'? | 'K183' expr)?
     | 'K045' name ('with' word 'K259'? | 'K188' expr)?
     | 'K046' name ('with' word 'K266'? | 'K193' expr)?
     | 'K047' name ('with' word 'K273'? | 'K198' expr)?
     | 'K048' name ('with' word 'K280'? | 'K203' expr)?
     | 'K049' name ('with' word 'K287'? | 'K208' expr)?
     | 'K050' name ('with' word 'K294'? | 'K213' expr)?
     | 'K051' name ('with' word 'K301'? | 'K218' expr)?
     | 'K052' name ('with' word 'K308'? | 'K223' expr)?
     | 'K053' name ('with' word 'K315'? | 'K228' expr)?
     | 'K054' name ('with' word 'K322'? | 'K233' expr)?
     | 'K055' name ('with' word 'K329'? | 'K238' expr)?
     | 'K056' name ('with' word 'K336'? | 'K243' expr)?
     | 'K057' name ('with' word 'K343'? | 'K248' expr)?
     | 'K058' name ('with' word 'K350'? | 'K253' expr)?
     | 'K059' name ('with' word 'K357'? | 'K258' expr)?
     | 'K060' name ('with' word 'K364'? | 'K263' expr)?
     | 'K061' name ('with' word 'K371'? | 'K268' expr)?
     | 'K062' name ('with' word 'K378'? | 'K273' expr)?
     | 'K063' name ('with' word 'K385'? | 'K278' expr)?
     | 'K064' name ('with' word 'K392'? | 'K283' expr)?
     | 'K065' name ('with' word 'K399'? | 'K288' expr)?
     | 'K066' name ('with' word 'K006'? | 'K293' expr)?
     | 'K067' name ('with' word 'K013'? | 'K298' expr)?
     | 'K068' name ('with' word 'K020'? | 'K303' expr)?
     | 'K069' name ('with' word 'K027'? | 'K308' expr)?
     | 'K070' name ('with' word 'K034'? | 'K313' expr)?
     | 'K071' name ('with' word 'K041'? | 'K318' expr)?
     | 'K072' name ('with' word 'K048'? | 'K323' expr)?
     | 'K073' name ('with' word 'K055'? | 'K328' expr)?
     | 'K074' name ('with' word 'K062'? | 'K333' expr)?
     | 'K075' name ('with' word 'K069'? | 'K338' expr)?
     | 'K076' name ('with' word 'K076'? | 'K343' expr)?
     | 'K077' name ('with' word 'K083'? | 'K348' expr)?
     | 'K078' name ('with' word 'K090'? | 'K353' expr)?
     | 'K079' name ('with' word 'K097'? | 'K358' expr)?
     | 'K080' name ('with' word 'K104'? | 'K363' expr)?
     | 'K081' name ('with' word 'K111'? | 'K368' expr)?
     | 'K082' name ('with' word 'K118'? | 'K373' expr)?
     | 'K083' name ('with' word 'K125'? | 'K378' expr)?
     | 'K084' name ('with' word 'K132'? | 'K383' expr)?
     | 'K085' name ('with' word 'K139'? | 'K388' expr)?
     | 'K086' name ('with' word 'K146'? | 'K393' expr)?
     | 'K087' name ('with' word 'K153'? | 'K398' expr)?
     | 'K088' name ('with' word 'K160'? | 'K003' expr)?
     | 'K089' name ('with' word 'K167'? | 'K008' expr)?
     | 'K090' name ('with' word 'K174'? | 'K013' expr)?
     | 'K091' name ('with' word 'K181'? | 'K018' expr)?
     | 'K092' name ('with' word 'K188'? | 'K023' expr)?
     | 'K093' name ('with' word 'K195'? | 'K028' expr)?
     | 'K094' name ('with' word 'K202'? | 'K033' expr)?
     | 'K095' name ('with' word 'K209'? | 'K038' expr)?
     | 'K096' name ('with' word 'K216'? | 'K043' expr)?
     | 'K097' name ('with' word 'K223'? | 'K048' expr)?
     | 'K098' name ('with' word 'K230'? | 'K053' expr)?
     | 'K099' name ('with' word 'K237'? | 'K058' expr)?
     | 'K100' name ('with' word 'K244'? | 'K063' expr)?
     | 'K101' name ('with' word 'K251'? | 'K068' expr)?
     | 'K102' name ('with' word 'K258'? | 'K073' expr)?
     | 'K103' name ('with' word 'K265'? | 'K078' expr)?
     | 'K104' name ('with' word 'K272'? | 'K083' expr)?
     | 'K105' name ('with' word 'K279'? | 'K088' expr)?
     | 'K106' name ('with' word 'K286'? | 'K093' expr)?
     | 'K107' name ('with' word 'K293'? | 'K098' expr)?
     ;
opts : 'with' word (',' word)* ;
expr : name | '(' expr ')' | expr '*' expr | expr '+' expr | expr 'is'? 'null' ;
name : (word '.' (word '.')?)? word ;
word : ID
     | 'K000' | 'K001' | 'K002' | 'K003' | 'K004' | 'K005' | 'K006' | 'K007' | 'K008' | 'K009' | 'K010' | 'K011'
     | 'K012' | 'K013' | 'K014' | 'K015' | 'K016' | 'K017' | 'K018' | 'K019' | 'K020' | 'K021' | 'K022' | 'K023'
     | 'K024' | 'K025' | 'K026' | 'K027' | 'K028' | 'K029' | 'K030' | 'K031' | 'K032' | 'K033' | 'K034' | 'K035'
     | 'K036' | 'K037' | 'K038' | 'K039' | 'K040' | 'K041' | 'K042' | 'K043' | 'K044' | 'K045' | 'K046' | 'K047'
     | 'K048' | 'K049' | 'K050' | 'K051' | 'K052' | 'K053' | 'K054' | 'K055' | 'K056' | 'K057' | 'K058' | 'K059'
     | 'K060' | 'K061' | 'K062' | 'K063' | 'K064' | 'K065' | 'K066' | 'K067' | 'K068' | 'K069' | 'K070' | 'K071'
     | 'K072' | 'K073' | 'K074' | 'K075' | 'K076' | 'K077' | 'K078' | 'K079' | 'K080' | 'K081' | 'K082' | 'K083'
     | 'K084' | 'K085' | 'K086' | 'K087' | 'K088' | 'K089' | 'K090' | 'K091' | 'K092' | 'K093' | 'K094' | 'K095'
     | 'K096' | 'K097' | 'K098' | 'K099' | 'K100' | 'K101' | 'K102' | 'K103' | 'K104' | 'K105' | 'K106' | 'K107'
     | 'K108' | 'K109' | 'K110' | 'K111' | 'K112' | 'K113' | 'K114' | 'K115' | 'K116' | 'K117' | 'K118' | 'K119'
     | 'K120' | 'K121' | 'K122' | 'K123' | 'K124' | 'K125' | 'K126' | 'K127' | 'K128' | 'K129' | 'K130' | 'K131'
     | 'K132' | 'K133' | 'K134' | 'K135' | 'K136' | 'K137' | 'K138' | 'K139' | 'K140' | 'K141' | 'K142' | 'K143'
     | 'K144' | 'K145' | 'K146' | 'K147' | 'K148' | 'K149' | 'K150' | 'K151' | 'K152' | 'K153' | 'K154' | 'K155'
     | 'K156' | 'K157' | 'K158' | 'K159' | 'K160' | 'K161' | 'K162' | 'K163' | 'K164' | 'K165' | 'K166' | 'K167'
     | 'K168' | 'K169' | 'K170' | 'K171' | 'K172' | 'K173' | 'K174' | 'K175' | 'K176' | 'K177' | 'K178' | 'K179'
     | 'K180' | 'K181' | 'K182' | 'K183' | 'K184' | 'K185' | 'K186' | 'K187' | 'K188' | 'K189' | 'K190' | 'K191'
     | 'K192' | 'K193' | 'K194' | 'K195' | 'K196' | 'K197' | 'K198' | 'K199' | 'K200' | 'K201' | 'K202' | 'K203'
     | 'K204' | 'K205' | 'K206' | 'K207' | 'K208' | 'K209' | 'K210' | 'K211' | 'K212' | 'K213' | 'K214' | 'K215'
     | 'K216' | 'K217' | 'K218' | 'K219' | 'K220' | 'K221' | 'K222' | 'K223' | 'K224' | 'K225' | 'K226' | 'K227'
     | 'K228' | 'K229' | 'K230' | 'K231' | 'K232' | 'K233' | 'K234' | 'K235' | 'K236' | 'K237' | 'K238' | 'K239'
     | 'K240' | 'K241' | 'K242' | 'K243' | 'K244' | 'K245' | 'K246' | 'K247' | 'K248' | 'K249' | 'K250' | 'K251'
     | 'K252' | 'K253' | 'K254' | 'K255' | 'K256' | 'K257' | 'K258' | 'K259' | 'K260' | 'K261' | 'K262' | 'K263'
     | 'K264' | 'K265' | 'K266' | 'K267' | 'K268' | 'K269' | 'K270' | 'K271' | 'K272' | 'K273' | 'K274' | 'K275'
     | 'K276' | 'K277' | 'K278' | 'K279' | 'K280' | 'K281' | 'K282' | 'K283' | 'K284' | 'K285' | 'K286' | 'K287'
     | 'K288' | 'K289' | 'K290' | 'K291' | 'K292' | 'K293' | 'K294' | 'K295' | 'K296' | 'K297' | 'K298' | 'K299'
     | 'K300' | 'K301' | 'K302' | 'K303' | 'K304' | 'K305' | 'K306' | 'K307' | 'K308' | 'K309' | 'K310' | 'K311'
     | 'K312' | 'K313' | 'K314' | 'K315' | 'K316' | 'K317' | 'K318' | 'K319' | 'K320' | 'K321' | 'K322' | 'K323'
     | 'K324' | 'K325' | 'K326' | 'K327' | 'K328' | 'K329' | 'K330' | 'K331' | 'K332' | 'K333' | 'K334' | 'K335'
     | 'K336' | 'K337' | 'K338' | 'K339' | 'K340' | 'K341' | 'K342' | 'K343' | 'K344' | 'K345' | 'K346' | 'K347'
     | 'K348' | 'K349' | 'K350' | 'K351' | 'K352' | 'K353' | 'K354' | 'K355' | 'K356' | 'K357' | 'K358' | 'K359'
     | 'K360' | 'K361' | 'K362' | 'K363' | 'K364' | 'K365' | 'K366' | 'K367' | 'K368' | 'K369' | 'K370' | 'K371'
     | 'K372' | 'K373' | 'K374' | 'K375' | 'K376' | 'K377' | 'K378' | 'K379' | 'K380' | 'K381' | 'K382' | 'K383'
     | 'K384' | 'K385' | 'K386' | 'K387' | 'K388' | 'K389' | 'K390' | 'K391' | 'K392' | 'K393' | 'K394' | 'K395'
     | 'K396' | 'K397' | 'K398' | 'K399'
     ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
