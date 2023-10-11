local m = require('model')
b1 = m.getModel('b1')
if (b1['4#gateState'].value == 0 and b1['4#cabinLight'] == 0) then
    m.write('b1', '4#openTheDoor', 1)
    return
end
if (b1['6#gateState'].value == 0 and b1['6#cabinLight'] == 0) then
    m.write('b1', '6#openTheDoor', 1)
    return
end
if (b1['8#gateState'].value == 0 and b1['8#cabinLight'] == 0) then
    m.write('b1', '8#openTheDoor', 1)
    return
end
if (b1['10#gateState'].value == 0 and b1['10#cabinLight'] == 0) then
    m.write('b1', '10#openTheDoor', 1)
    return
end