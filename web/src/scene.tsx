export function Landscape(){
return <svg className="view" aria-hidden="true" viewBox="0 0 640 220" preserveAspectRatio="xMaxYMax slice">
<defs><linearGradient id="sky" x2="0" y2="1"><stop stopColor="#b6dcf8"/><stop offset="1" stopColor="#fff4d2"/></linearGradient>
<linearGradient id="fade"><stop stopColor="#e9f4ff"/><stop offset=".48" stopColor="#e9f4ff" stopOpacity="0"/></linearGradient>
<path id="pine" d="m0 0 6 13h-3l6 12h-4l7 14h-24l7-14h-4l6-12h-3Z"/></defs>
<path fill="url(#sky)" d="M0 0H640V220H0z"/>
<circle cx="428" cy="82" r="52" fill="#fff3ca" opacity=".58"/><circle cx="428" cy="82" r="41" fill="#ffd46a"/>
<path fill="#fff" opacity=".82" d="M161 57q3-8 22-8 21-26 48-5 18-3 27 9l21 4ZM464 56q11-10 23-8 13-27 42-11 12-1 27 11l31 8Z"/>
<path fill="#92bddf" d="M0 120 148 76 205 96 287 54 321 74 343 67 410 103 470 78 514 85 579 51 660 66V220H0Z"/>
<path fill="#d9e8f2" d="m242 77 45-23 34 20 22-7 32 17-28-8-7 7-16-3-15 5-24-19-9 10-10-4Z"/>
<path fill="#619ac4" d="M0 150Q85 119 186 122L300 85Q348 88 413 120L530 79 650 93V220H0Z"/>
<path fill="#347ca0" d="M0 126Q145 91 261 117L351 133Q380 137 450 111L650 71V220H0Z"/>
<path fill="#add8ed" d="M0 136Q301 141 512 125L650 220H0Z"/>
<path fill="#fff7d5" d="m282 145 164-12-47 8 34 1-121 10 69-9Z"/>
<path fill="#83b887" d="M0 142Q175 98 334 150L166 173H0ZM650 99Q485 113 428 144L318 220H650Z"/>
<path fill="#efc45c" d="M0 148Q152 117 312 162L480 220H0Z"/>
<path fill="#5c9876" d="M650 124Q430 120 273 220H650Z"/>
<path fill="#ffe5ab" d="M323 220Q499 163 427 156T483 134Q386 151 447 153T388 220Z"/>
<g fill="#31686a">{[486,498,514,535,558,568,583,597,616,639].map((x,i)=><use key={x} href="#pine" transform={'translate('+x+' '+(108-i*3-i%2*13)+') scale('+(0.53+i*.06+i%2*.29)+')'}/>)}</g>
<path fill="#265d67" d="M440 220Q521 154 650 147V220Z"/>
<g fill="#1e4c5f">{[535,551,575,598,627].map((x,i)=><use key={x} href="#pine" transform={'translate('+x+' '+(136-i*17)+') scale('+(1+i*.5)+')'}/>)}</g>
<path d="M319 33q7-1 11 5 1-7 9-9m-38 17q5 0 7 4 2-5 6-5m33-24q5 0 7 3 2-5 7-5" fill="none" stroke="#396584" strokeWidth="2" strokeLinecap="round"/>
<path fill="url(#fade)" d="M0 0H640V220H0Z"/></svg>}
