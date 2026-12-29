#!/usr/bin/env python3
"""Importación conservadora de los XLS originales. No modifica los libros."""
import argparse, hashlib, json, re, unicodedata
from pathlib import Path
from datetime import datetime, date
from decimal import Decimal, ROUND_HALF_UP
import xlrd

def norm(v):return ''.join(c for c in unicodedata.normalize('NFD',str(v).strip().upper()) if unicodedata.category(c)!='Mn')
def money(v):
 if isinstance(v,(int,float)):return int((Decimal(str(v))*100).quantize(Decimal('1'),rounding=ROUND_HALF_UP))
 if not str(v).strip():return None
 return None

def value(c,b):
 if c.ctype==xlrd.XL_CELL_DATE:
  try:return xlrd.xldate_as_datetime(c.value,b.datemode).isoformat()[:10]
  except Exception:pass
 if isinstance(c.value,float) and c.value.is_integer():return str(int(c.value))
 return str(c.value).strip()

def extract_date(c,b):
 raw=value(c,b)
 if not raw:return '',raw,'Fecha sin completar'
 if c.ctype in [xlrd.XL_CELL_NUMBER,xlrd.XL_CELL_DATE]:
  try:
   d=xlrd.xldate_as_datetime(c.value,b.datemode).date()
   if d.year<2000 or d.year>date.today().year+1:return '',raw,'Fecha numérica fuera del rango esperado; revisar'
   return d.isoformat(),raw,''
  except Exception:return '',raw,'Fecha numérica inválida'
 for fmt in ['%d/%m/%Y','%d/%m/%y','%d-%m-%Y','%Y-%m-%d']:
  try:
   d=datetime.strptime(raw,fmt).date()
   if d.year<2000 or d.year>date.today().year+1:break
   return d.isoformat(),raw,''
  except ValueError:pass
 return '',raw,'Fecha escrita como texto; revisar'

def run(folder,out):
 dataset={'version':1,'accounts':[],'movements':[],'sources':[],'sheets':[],'imported_at':datetime.now().astimezone().isoformat(),'notes':['Los saldos son los valores guardados en Excel, sin recalcular sus fórmulas.','No se determina vencimiento, estado de cobro ni moneda a partir de notas ambiguas.','Los bloques paralelos y las secciones se mantienen separados.']}
 for filename,kind in [('CUENTA CORRIENTE CLIENTES.xls','cliente'),('CUENTA CORRIENTE PROVEEDORES.xls','proveedor')]:
  p=folder/filename;book=xlrd.open_workbook(str(p));filehash=hashlib.sha256(p.read_bytes()).hexdigest();dataset['sources'].append({'name':filename,'sha256':filehash,'sheet_count':book.nsheets})
  for sheet in book.sheets():
   rawrows=[]
   for r in range(sheet.nrows):
    row=[{'cell':f'{xlrd.formula.colname(c)}{r+1}','value':value(sheet.cell(r,c),book),'type':sheet.cell_type(r,c)} for c in range(sheet.ncols) if sheet.cell_value(r,c)!='']
    if row:rawrows.append({'row':r+1,'cells':row})
   headers=[]
   for r in range(sheet.nrows):
    for c in range(sheet.ncols):
     if norm(sheet.cell_value(r,c))!='FECHA':continue
     mapping={};end=next((j for j in range(c+1,sheet.ncols) if norm(sheet.cell_value(r,j))=='FECHA'),sheet.ncols)
     for j in range(c,end):
      label=norm(sheet.cell_value(r,j))
      if label in ['FECHA','CREDITO','DEBITO','SALDO','REMITO','RTO/RCBO','FACTURA','CONCEPTO','PRODUCTO']:mapping[label]=j
      if label=='SALDO':break
     if all(k in mapping for k in ['FECHA','CREDITO','DEBITO','SALDO']):headers.append((r,c,mapping))
   sheetrecord={'file':filename,'name':sheet.name,'kind':kind,'rows':sheet.nrows,'columns':sheet.ncols,'status':'importada' if headers else ('vacía' if not rawrows else 'revisión manual'),'raw':rawrows,'account_ids':[]}
   dataset['sheets'].append(sheetrecord)
   for hi,(hr,start,cols) in enumerate(headers):
    end=next((r for r,c,m in headers[hi+1:] if c==start),sheet.nrows)
    key=f'{filename}|{sheet.name}|{hr}|{start}';aid=hashlib.sha256(key.encode()).hexdigest()[:16];sheetrecord['account_ids'].append(aid)
    span=f'{xlrd.formula.colname(start)}{hr+1}:{xlrd.formula.colname(cols["SALDO"])}{end}'
    account={'id':aid,'name':sheet.name.strip(),'kind':kind,'source_file':filename,'source_sheet':sheet.name,'source_range':span,'currency':'ARS','currency_confirmed':False,'reviewed':False,'sign':1,'sign_confirmed':False,'notes':'','header_notes':[], 'warnings':[], 'opening_cents':0,'source_balance_cents':None,'computed_cents':0,'last_date':'','imported_movements':0,'difference_count':0,'revision':1}
    for r in range(hr):
     cells_before=[f'{xlrd.formula.colname(c)}{r+1}: {value(sheet.cell(r,c),book)}' for c in range(sheet.ncols) if sheet.cell_value(r,c)!='']
     if cells_before:account['header_notes'].append(' · '.join(cells_before))
    # Una indicación USD inmediatamente sobre la columna saldo es evidencia explícita.
    nearby=' '.join(value(sheet.cell(r,cols['SALDO']),book) for r in range(max(0,hr-2),hr))
    if re.search(r'(?i)u\$s|us\$|usd',nearby):account['currency']='USD';account['warnings'].append('Referencia explícita a dólares sobre la columna saldo; confirmar moneda.')
    if sum(c==start for _,c,_ in headers)>1:account['warnings'].append('La hoja tiene secciones verticales separadas; no se consolidaron.')
    if len(set(c for _,c,_ in headers))>1:account['warnings'].append('La hoja contiene cuentas paralelas; confirmar qué representa este bloque.')
    if norm(sheet.name).startswith('VACIO'):account['warnings'].append('La hoja tiene un nombre genérico; confirmar titular.')
    candidates=[];last=None;votes={1:0,-1:0}
    for r in range(hr+1,end):
     def cell(k):return sheet.cell(r,cols[k])
     credit=money(cell('CREDITO').value);debit=money(cell('DEBITO').value);balance=money(cell('SALDO').value)
     cred=credit or 0;deb=debit or 0
     mapping_values={j:value(sheet.cell(r,j),book) for j in range(start,cols['SALDO']+1) if sheet.cell_value(r,j)!=''}
     real=any(j!=cols['SALDO'] and v for j,v in mapping_values.items())
     if balance is not None:account['source_balance_cents']=balance
     if not real:
      if balance is not None and last is not None and abs(balance-last)>1:account['warnings'].append(f'Saldo cambia sin movimiento en {xlrd.formula.colname(cols["SALDO"])}{r+1}.')
      if balance is not None:last=balance
      continue
     if not cred and not deb and balance is None and not any(value(cell(k),book) for k in ['CREDITO','DEBITO']):continue
     if last is not None and balance is not None and cred!=deb:
      for sign in [1,-1]:
       if abs(last+sign*(cred-deb)-balance)<=1:votes[sign]+=1
     candidates.append((r,cred,deb,balance,last,mapping_values))
     if balance is not None:last=balance
    account['sign']=-1 if votes[-1]>votes[1] else 1
    if not max(votes.values()):account['warnings'].append('No se pudo inferir el sentido del saldo; revisar antes de registrar movimientos.')
    elif min(votes.values()):account['warnings'].append('Hay movimientos con sentidos de saldo contradictorios; revisar diferencias.')
    previous=None;computed=0
    for r,credit,debit,balance,prior,raw in candidates:
     dateiso,rawdate,datewarning=extract_date(cell_date:=sheet.cell(r,cols['FECHA']),book)
     warning=[]
     if datewarning:warning.append(datewarning)
     for k in ['CREDITO','DEBITO','SALDO']:
      cc=sheet.cell(r,cols[k]);txt=value(cc,book)
      if txt and money(cc.value) is None:warning.append(f'{k.title()} no numérico en {xlrd.formula.colname(cols[k])}{r+1}')
     delta=account['sign']*(credit-debit)
     if previous is None:
      # Sólo un saldo sin débitos/créditos se interpreta como apertura explícita.
      if balance is not None and credit==0 and debit==0:account['opening_cents']=balance;computed=balance
      elif prior is not None:account['opening_cents']=prior;computed=prior+delta
      else:computed=delta
     else:computed+=delta
     if balance is not None and abs(computed-balance)>1:
      warning.append('El saldo guardado no coincide con apertura y movimientos acumulados');account['difference_count']+=1
     previous=balance if balance is not None else (previous or 0)+delta
     refcols=[cols[k] for k in ['REMITO','RTO/RCBO'] if k in cols]
     conceptcols=[j for j in range(start,cols['SALDO']+1) if j not in [cols['FECHA'],cols['CREDITO'],cols['DEBITO'],cols['SALDO'],cols.get('FACTURA',-1),*refcols]]
     # Notas laterales: se conservan sin incorporarlas a los importes ni a otro bloque.
     nextstart=min([c for rr,c,m in headers if rr==hr and c>start] or [sheet.ncols])
     extras=[f'{xlrd.formula.colname(j)}{r+1}: {value(sheet.cell(r,j),book)}' for j in range(cols['SALDO']+1,nextstart) if sheet.cell_value(r,j)!='']
     mid=hashlib.sha256(f'{key}|{r}'.encode()).hexdigest()[:20]
     dataset['movements'].append({'id':mid,'account_id':aid,'date':dateiso,'raw_date':rawdate,'reference':' / '.join(value(sheet.cell(r,j),book) for j in refcols if sheet.cell_value(r,j)!=''),'invoice':value(sheet.cell(r,cols['FACTURA']),book) if 'FACTURA' in cols else '', 'concept':' · '.join(value(sheet.cell(r,j),book) for j in conceptcols if sheet.cell_value(r,j)!=''),'credit_cents':credit,'debit_cents':debit,'source_balance_cents':balance,'notes':' · '.join(extras),'source_row':r+1,'imported':True,'warnings':warning,'created_at':'','created_by':'Excel','type':'importado','voided':False})
     account['imported_movements']+=1
     if dateiso:account['last_date']=max(account['last_date'],dateiso)
    account['computed_cents']=computed
    if account['difference_count']:account['warnings'].append(f'{account["difference_count"]} filas con diferencia respecto del cálculo acumulado; no se ajustaron saldos.')
    if account['source_balance_cents'] is not None and abs(computed-account['source_balance_cents'])>1:account['warnings'].append('El saldo final guardado difiere de la suma histórica; se conserva el de Excel como saldo inicial de trabajo.')
    account['warnings'].append('Confirmar moneda y sentido del saldo antes de habilitar movimientos nuevos.')
    dataset['accounts'].append(account)
 out.parent.mkdir(parents=True,exist_ok=True);out.write_text(json.dumps(dataset,ensure_ascii=False,indent=2))
 print(json.dumps({'accounts':len(dataset['accounts']),'movements':len(dataset['movements']),'sheets':len(dataset['sheets']),'manual_sheets':[s['name'] for s in dataset['sheets'] if s['status']=='revisión manual'],'empty_sheets':sum(s['status']=='vacía' for s in dataset['sheets']),'accounts_with_differences':sum(a['difference_count']>0 for a in dataset['accounts'])},ensure_ascii=False,indent=2))
if __name__=='__main__':
 ap=argparse.ArgumentParser();ap.add_argument('--source',type=Path,default=Path('archivos'));ap.add_argument('--out',type=Path,default=Path('gestion/data/import-inicial.json'));args=ap.parse_args();run(args.source,args.out)
