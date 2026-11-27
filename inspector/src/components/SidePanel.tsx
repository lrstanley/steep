import { ColorsPanel } from '@/components/ColorsPanel'
import { EventDetail } from '@/components/EventDetail'
import { RecordingPanel } from '@/components/RecordingPanel'
import { StatePanel } from '@/components/StatePanel'
import { Tabs, TabsList, TabsPanel, TabsTab } from '@/components/ui/tabs'
import { setState, useInspector } from '@/inspector'

const tabs = [
  { value: 'event', label: 'Event', panel: EventDetail },
  { value: 'state', label: 'Terminal', panel: StatePanel },
  { value: 'colors', label: 'Colors', panel: ColorsPanel },
  { value: 'recording', label: 'Recording', panel: RecordingPanel },
]

export function SidePanel() {
  const tab = useInspector(s => s.panelTab)
  return (
    <Tabs value={tab} onValueChange={v => v && setState({ panelTab: v })} className="flex h-full flex-col gap-0">
      <div className="flex h-10 shrink-0 items-center border-b px-2">
        <TabsList className="h-7 gap-1" aria-label="Inspector">
          {tabs.map(t => <TabsTab key={t.value} value={t.value} className="px-2 text-[13px]">{t.label}</TabsTab>)}
        </TabsList>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto scrollbar-thin">
        {tabs.map(t => (
          <TabsPanel key={t.value} value={t.value}>
            <t.panel />
          </TabsPanel>
        ))}
      </div>
    </Tabs>
  )
}
