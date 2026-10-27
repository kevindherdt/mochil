// Bounded line comparison keeps revision history responsive for large notes.
export function diffLines(before,after,maximumLines=400){
  const oldLines=before.split('\n'),newLines=after.split('\n')
  if(oldLines.length>maximumLines||newLines.length>maximumLines)return null
  const table=Array.from({length:oldLines.length+1},()=>new Uint16Array(newLines.length+1))
  for(let i=oldLines.length-1;i>=0;i--)for(let j=newLines.length-1;j>=0;j--)table[i][j]=oldLines[i]===newLines[j]?table[i+1][j+1]+1:Math.max(table[i+1][j],table[i][j+1])
  const result=[];let i=0,j=0
  while(i<oldLines.length&&j<newLines.length){if(oldLines[i]===newLines[j]){result.push({kind:'same',text:oldLines[i++]});j++}else if(table[i+1][j]>=table[i][j+1])result.push({kind:'remove',text:oldLines[i++]});else result.push({kind:'add',text:newLines[j++]})}
  while(i<oldLines.length)result.push({kind:'remove',text:oldLines[i++]})
  while(j<newLines.length)result.push({kind:'add',text:newLines[j++]})
  return result
}
